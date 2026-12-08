#!/usr/bin/env bash
# 生产发布：按提交 sha 构建并打标签、健康检查通过才保留、失败自动回滚。
#
# 构建方式（关键）：
#   最省时的路是「本机交叉编译 + 服务器组装」——生产是弱 VPS（2 核 1.6GB），
#   在服务器上 `docker build` 编 Go 会被内存拖到几十分钟；本机用 buildx 模拟
#   amd64 跑 Go 编译（QEMU）同样极慢（实测卡 30 分钟未完成）。
#   Go 原生支持交叉编译，不经过 QEMU：本机 `GOOS=linux GOARCH=amd64 go build`
#   约 30 秒出静态二进制；前端本机 `vite build` 约 2 秒；再把二进制 + dist 传到
#   服务器，用 alpine 基础镜像秒级组装运行时镜像。
#
#   因此本脚本默认走这条「交叉编译 + 组装」路径（RELEASE_MODE=assemble）。
#   没有本机 Go/Node 时可用 RELEASE_MODE=docker 回退到服务器本地 docker build
#   （慢，但无需交叉编译环境）。
#
# 设计目标是「发布可逆」：
#   1. 每次构建的镜像带 folio:${SHA} 标签，不做 `image prune` 全清，保留最近 N 版；
#   2. 新容器起不来或健康检查失败，自动切回上一版 sha 镜像；
#   3. 拉代码失败时可用 --no-pull 跳过 git，直接在当前代码上构建（离线兜底）。
#
# 用法：
#   ./scripts/deploy.sh             # 正常发布（交叉编译 + 组装）
#   ./scripts/deploy.sh --no-pull   # 跳过 git pull，直接构建当前工作区
#   RELEASE_MODE=docker ./scripts/deploy.sh   # 回退：在服务器本地 docker build
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

# assemble 模式从本机跑、经 ssh 部署到服务器：DEPLOY_HOST 是 ssh 目标。
# 直接在服务器上跑脚本时，请用 RELEASE_MODE=docker（在服务器本地构建）。
DEPLOY_HOST="${FOLIO_DEPLOY_HOST:-}"
KEEP_IMAGES="${FOLIO_KEEP_IMAGES:-3}"
HEALTH_URL="${FOLIO_HEALTH_URL:-http://127.0.0.1:8080/api/health}"
HEALTH_RETRIES="${FOLIO_HEALTH_RETRIES:-30}"

NO_PULL=0
for arg in "$@"; do
  case "$arg" in
    --no-pull) NO_PULL=1 ;;
    *) echo "未知参数: $arg" >&2; exit 1 ;;
  esac
done

if [ ! -f .env ]; then
  echo "缺少 .env，请先按 README 配置生产环境变量。" >&2
  exit 1
fi

RELEASE_MODE="${RELEASE_MODE:-assemble}"
DEPLOY_HOST="${FOLIO_DEPLOY_HOST:-}"
REMOTE_DIR="${FOLIO_REMOTE_DIR:-/opt/folio}"

# compose 需要在「镜像所在的机器」上跑：
#   - docker 模式 = 在服务器本机发布，直接本地 compose；
#   - assemble 模式 = 本机编、服务器组装，compose 必须经 ssh 在服务器上执行。
compose() {
  if [ "$RELEASE_MODE" = "assemble" ]; then
    ssh "$DEPLOY_HOST" "cd '$REMOTE_DIR' && FOLIO_IMAGE='${FOLIO_IMAGE:-}' docker compose -f docker-compose.yml -f docker-compose.edge.yml $*"
  else
    docker compose -f docker-compose.yml -f docker-compose.edge.yml "$@"
  fi
}

# health_ok 用应用自带的 /api/health 探测；只看 HTTP 200。
health_ok() {
  curl -fsS --max-time 3 "$HEALTH_URL" >/dev/null 2>&1
}

wait_healthy() {
  local i
  for ((i = 1; i <= HEALTH_RETRIES; i++)); do
    if [ "$RELEASE_MODE" = "assemble" ]; then
      # assemble 模式：/api/health 在服务器 127.0.0.1:8080，本机打不到，经 ssh 探。
      ssh "$DEPLOY_HOST" "curl -fsS --max-time 3 '$HEALTH_URL' >/dev/null 2>&1" && return 0
    else
      health_ok && return 0
    fi
    sleep 2
  done
  return 1
}

# 当前正在跑的应用镜像 sha 标签（没有则空）。
current_tag() {
  if [ "$RELEASE_MODE" = "assemble" ]; then
    ssh "$DEPLOY_HOST" "docker inspect --format '{{ index .Config.Labels \"folio.sha\" }}' \$(docker ps -q -f name=folio-app-1 2>/dev/null) 2>/dev/null" || true
  else
    docker inspect --format '{{ index .Config.Labels "folio.sha" }}' "$(compose ps -q app 2>/dev/null)" 2>/dev/null || true
  fi
}

# 记录上一版用于回滚。
PREV_TAG="$(current_tag || true)"

if [ "$NO_PULL" -eq 0 ]; then
  echo "拉取最新代码…"
  if ! git pull --ff-only; then
    echo "git pull 失败。可在当前工作区用 --no-pull 直接构建，或用 git bundle 手动同步。" >&2
    exit 1
  fi
else
  echo "跳过 git pull（--no-pull）"
fi

SHA="$(git rev-parse --short HEAD)"
IMAGE_TAG="folio:${SHA}"
RELEASE_MODE="${RELEASE_MODE:-assemble}"

# build_local 是回退路径：在服务器本地 docker build（慢，依赖本机 Go/Node 镜像）。
build_local() {
  echo "在服务器本地构建镜像（RELEASE_MODE=docker，较慢）…"
  docker build --build-arg "FOLIO_SHA=$SHA" -t "$IMAGE_TAG" -t folio:latest .
}

# build_assemble 是默认路径：本机交叉编译 Go + 构建前端，再传服务器组装。
# 需要本机有 go、node/npm；任一缺失则自动回退到 docker 本地构建。
build_assemble() {
  local go_bin node_ok
  go_bin="$(command -v go || true)"
  [ -x /usr/local/go/bin/go ] && go_bin=/usr/local/go/bin/go
  if [ -z "$go_bin" ] || ! command -v node >/dev/null 2>&1; then
    echo "本机缺少 go 或 node，回退到服务器本地构建。" >&2
    build_local
    return
  fi
  if [ -z "$DEPLOY_HOST" ]; then
    echo "assemble 模式需要 FOLIO_DEPLOY_HOST（ssh 目标，如 root@1.2.3.4）。" >&2
    echo "若你是在服务器本机发布，请改用 RELEASE_MODE=docker。" >&2
    exit 1
  fi

  local work
  work="$(mktemp -d)"
  trap 'rm -rf "$work"' RETURN

  echo "1/4 交叉编译 Go 二进制（linux/amd64）…"
  ( cd server && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 "$go_bin" build \
      -trimpath -ldflags "-s -w" -o "$work/folio" . )

  echo "2/4 构建前端 dist…"
  ( cd web && npm run build >/dev/null )

  echo "3/4 打包并传送到服务器…"
  mkdir -p "$work/web"
  cp -R web/dist "$work/web/dist"

  # 组装用 Dockerfile 随包带上，远端只解包 + docker build，不重新编译。
  cat > "$work/Dockerfile" <<'DOCKER'
FROM alpine:3.22
ARG FOLIO_SHA=dev
LABEL folio.sha="${FOLIO_SHA}"
# 不再 apk add：CA 证书 alpine 基础镜像已带，时区数据由 Go 的 time/tzdata 嵌进二进制。
# 这一步原本要去 alpine CDN 拉包，弱 VPS 上会把部署卡住十几分钟。
WORKDIR /app
COPY folio /app/folio
COPY web/dist /app/web/dist
RUN mkdir -p /app/data/uploads
ENV FOLIO_ADDR=:8080 FOLIO_WEB=/app/web/dist FOLIO_DB=/app/data/folio.db FOLIO_UPLOAD_DIR=/app/data/uploads TZ=Asia/Shanghai
EXPOSE 8080
CMD ["/app/folio"]
DOCKER
  tar -czf "$work/folio-rt.tar.gz" -C "$work" folio web Dockerfile

  local remote="/tmp/folio-rt-$(date +%s)"
  scp -q "$work/folio-rt.tar.gz" "$DEPLOY_HOST:$remote.tar.gz"
  echo "4/4 服务器组装镜像…"
  ssh "$DEPLOY_HOST" "set -e
    rm -rf '$remote' && mkdir -p '$remote'
    tar -xzf '$remote.tar.gz' -C '$remote' 2>/dev/null
    cd '$remote' && docker build --build-arg FOLIO_SHA='$SHA' \
      -t '$IMAGE_TAG' -t folio:latest -t folio-app:latest -f Dockerfile . >/dev/null
    cd / && rm -rf '$remote' '$remote.tar.gz'"
}

case "$RELEASE_MODE" in
  assemble) build_assemble ;;
  docker)   build_local ;;
  *) echo "未知的 RELEASE_MODE=$RELEASE_MODE（可选 assemble / docker）" >&2; exit 1 ;;
esac

# compose 用到的是 build 出来的镜像名；用 FOLIO_IMAGE 让 compose 指向带 sha 的标签。
export FOLIO_IMAGE="$IMAGE_TAG"

echo "启动新容器…"
if ! compose up -d app; then
  echo "容器启动失败，回滚…" >&2
  if [ -n "$PREV_TAG" ]; then
    export FOLIO_IMAGE="$PREV_TAG"
    compose up -d app || true
  fi
  exit 1
fi

if ! wait_healthy; then
  echo "健康检查失败，回滚到上一版…" >&2
  compose logs --tail 80 app || true
  if [ -n "$PREV_TAG" ]; then
    export FOLIO_IMAGE="$PREV_TAG"
    compose up -d app || true
    wait_healthy || echo "上一版也未通过健康检查，请立即人工介入。" >&2
  else
    echo "没有可回滚的上一版镜像。" >&2
  fi
  exit 1
fi

echo "新版本健康检查通过。"
compose up -d  # 补齐 caddy 等依赖服务

# 只清理未打标签的中间层，保留最近 KEEP_IMAGES 个 folio:<sha> 镜像。
# 镜像在服务器上，清理也要在服务器执行（assemble 模式经 ssh）。
echo "清理旧镜像（保留最近 $KEEP_IMAGES 版）…"
PRUNE_SCRIPT="docker image prune -f >/dev/null; docker images --format '{{.Repository}}:{{.Tag}}' | grep -E '^folio:[0-9a-f]+$' | tail -n +$((KEEP_IMAGES + 1)) | while read -r tag; do echo \"  删除旧版 \$tag\"; docker rmi \"\$tag\" >/dev/null 2>&1 || true; done"
if [ "$RELEASE_MODE" = "assemble" ]; then
  ssh "$DEPLOY_HOST" "$PRUNE_SCRIPT"
else
  eval "$PRUNE_SCRIPT"
fi

echo "完成。当前版本：$SHA（上一版：${PREV_TAG:-无}）"
compose ps
