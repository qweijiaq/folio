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
