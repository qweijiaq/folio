# 发布与回滚

发布应当是**可逆**的。这个仓库的 `scripts/deploy.sh` 按提交 sha 打标签、
健康检查失败自动回滚，只保留最近 3 版镜像。

## 发布

```bash
cd /opt/folio
./scripts/deploy.sh
```

脚本做的事：

1. `git pull --ff-only`（服务器访问 GitHub 超时见 `DEPLOY.md` 10.10）；
2. `docker build --build-arg FOLIO_SHA=<sha> -t folio:<sha> -t folio:latest .`；
3. `FOLIO_IMAGE=folio:<sha> compose up -d app`；
4. 探测 `http://127.0.0.1:8080/api/health`，最多约 60 秒；
5. 健康检查失败 → 自动用上一版 sha 镜像重启；
6. 成功后清理未打标签的中间层，保留最近 3 个 `folio:<sha>`。

离线兜底（服务器拉不到代码）：

```bash
./scripts/deploy.sh --no-pull
```

它跳过 `git pull`，直接在当前工作区构建。工作区可以用 `git bundle` 同步，
见 `DEPLOY.md` 10.10。

## 小内存服务器：交叉编译 + 组装，不要在本机编译也不要用 QEMU

这台 1.6GB / 2 核的共享机跑 `docker build` 时 `go build` 会被内存拖到几十分钟；
在 Apple Silicon 上用 buildx 模拟 amd64 跑 Go 编译（QEMU）同样极慢（实测卡 30 分钟）。

正确做法是让 Go 原生交叉编译（不经过 QEMU），前端本机构建，再把产物传到服务器用 alpine
组装运行时镜像。`scripts/deploy.sh` 默认已封装这条路径：

```bash
FOLIO_DEPLOY_HOST=root@SERVER ./scripts/deploy.sh
```

手工等价步骤：

```bash
SHA=$(git rev-parse --short HEAD)
# 1) 本机交叉编译（约 30s），不经过 QEMU
( cd server && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /tmp/folio . )
# 2) 本机构建前端
( cd web && npm run build )
# 3) 传服务器，用 alpine 组装
mkdir -p /tmp/rt/web && cp /tmp/folio /tmp/rt/folio && cp -R web/dist /tmp/rt/web/dist
cat > /tmp/rt/Dockerfile <<'DOCKER'
FROM alpine:3.22
ARG FOLIO_SHA=dev
LABEL folio.sha="${FOLIO_SHA}"
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY folio /app/folio
COPY web/dist /app/web/dist
RUN mkdir -p /app/data/uploads
ENV FOLIO_ADDR=:8080 FOLIO_WEB=/app/web/dist FOLIO_DB=/app/data/folio.db FOLIO_UPLOAD_DIR=/app/data/uploads TZ=Asia/Shanghai
EXPOSE 8080
CMD ["/app/folio"]
DOCKER
tar -czf /tmp/rt.tar.gz -C /tmp/rt . && scp /tmp/rt.tar.gz root@SERVER:/tmp/rt.tar.gz
ssh root@SERVER 'rm -rf /tmp/rt && mkdir /tmp/rt && tar -xzf /tmp/rt.tar.gz -C /tmp/rt && cd /tmp/rt && docker build --build-arg FOLIO_SHA='"$SHA"' -t folio:'"$SHA"' -t folio:latest -t folio-app:latest .'
ssh root@SERVER 'cd /opt/folio && FOLIO_IMAGE=folio:'"$SHA"' docker compose -f docker-compose.yml -f docker-compose.edge.yml up -d --force-recreate --no-deps app'
```

要点：

- 交叉编译用 `GOOS=linux GOARCH=amd64`，不需要 `--platform`、不需要 Docker Desktop 的 QEMU。
- 必须同时打 `folio:latest` 与 `folio-app:latest`（compose 默认引用前者）。
- 服务器直连 proxy.golang.org 超时，但交叉编译在本机做，不受影响。

## Caddy 配置在卷里，不在仓库

`/opt/folio/deploy/Caddyfile` 的内容只有 `import /config/sites/*.caddy`，
站点块在 Docker 卷 `folio_caddy-config` 的 `sites/` 下。`git pull` 会把该文件覆盖回
仓库模板，**导致整站不可用**。发布前先 stash，拉取后再恢复：

```bash
git stash push -- deploy/Caddyfile
git pull --ff-only
git checkout stash@{0} -- deploy/Caddyfile
```

改站点配置请直接改卷里的 `sites/folio.caddy`，然后
`docker exec folio-caddy-1 caddy reload --config /etc/caddy/Caddyfile`。
安全头由应用统一发，卷内站点块不要再重复设置。

## 回滚

先看现在跑的是哪一版、上一版是哪个 sha：

```bash
cd /opt/folio
docker inspect --format '{{ index .Config.Labels "folio.sha" }}' \
  "$(docker compose -f docker-compose.yml -f docker-compose.edge.yml ps -q app)"
docker images 'folio:*' --format '{{.Repository}}:{{.Tag}} {{.CreatedAt}}'
```

指定旧镜像重启：

```bash
FOLIO_IMAGE=folio:<旧sha> \
  docker compose -f docker-compose.yml -f docker-compose.edge.yml up -d app
curl -fsS https://folio.weijia.asia/api/health
```

若旧镜像已被清理，重新从对应提交构建：

```bash
git fetch origin
git checkout <旧sha>
./scripts/deploy.sh --no-pull
git checkout main
```

## 发布后自检

```bash
curl -fsS https://folio.weijia.asia/api/health
curl -fsS -o /dev/null -w '%{http_code}\n' https://folio.weijia.asia/            # 200
curl -fsS -o /dev/null -w '%{http_code}\n' https://folio.weijia.asia/api/docs/999999  # 404，不是 200 空页
curl -fsS https://folio.weijia.asia/feed.xml | head -n 5
```

`/api/docs/999999` 必须是 404：软 404（200 + 空白页 + 自指 canonical）会让
爬虫持续收录低质页，也是判断「新版本真的生效」的可靠信号。
