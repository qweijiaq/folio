#!/usr/bin/env bash
# 生产发布：按提交 sha 构建并打标签、健康检查通过才保留、失败自动回滚。
#
# 设计目标是「发布可逆」：
#   1. 每次构建的镜像带 folio:${SHA} 标签，不做 `image prune` 全清，保留最近 N 版；
#   2. 新容器起不来或健康检查失败，自动切回上一版 sha 镜像；
#   3. 拉代码失败时可用 --no-pull 跳过 git，直接在当前代码上构建（离线兜底）。
#
# 用法：
#   ./scripts/deploy.sh             # 正常发布
#   ./scripts/deploy.sh --no-pull   # 跳过 git pull，直接构建当前工作区
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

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

compose() { docker compose -f docker-compose.yml -f docker-compose.edge.yml "$@"; }

# health_ok 用应用自带的 /api/health 探测；只看 HTTP 200。
health_ok() {
  curl -fsS --max-time 3 "$HEALTH_URL" >/dev/null 2>&1
}

wait_healthy() {
  local i
  for ((i = 1; i <= HEALTH_RETRIES; i++)); do
    if health_ok; then return 0; fi
    sleep 2
  done
  return 1
}

# 当前正在跑的应用镜像 sha 标签（没有则空）。
current_tag() {
  docker inspect --format '{{ index .Config.Labels "folio.sha" }}' "$(compose ps -q app 2>/dev/null)" 2>/dev/null || true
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
echo "构建镜像 $IMAGE_TAG …"
# 用 build args 注入版本标签，Dockerfile 里通过 LABEL 写进镜像。
docker build --build-arg "FOLIO_SHA=$SHA" -t "$IMAGE_TAG" -t folio:latest .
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
echo "清理旧镜像（保留最近 $KEEP_IMAGES 版）…"
docker image prune -f >/dev/null
# 按创建时间倒序列出 folio:* 标签镜像，删掉除 latest 外超出的旧 sha。
docker images --format '{{.Repository}}:{{.Tag}} {{.CreatedAt}}' \
  | awk '$1 ~ /^folio:[0-9a-f]+$/ {print $1}' \
  | tail -n +$((KEEP_IMAGES + 1)) \
  | while read -r tag; do
      echo "  删除旧版 $tag"
      docker rmi "$tag" >/dev/null 2>&1 || true
    done

echo "完成。当前版本：$SHA（上一版：${PREV_TAG:-无}）"
compose ps
