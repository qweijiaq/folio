# 备份与恢复

站点的数据有四份，分别在不同地方：

| 数据 | 位置 | 备份方式 |
|---|---|---|
| 数据库（内容、用户、评论、策展…） | MySQL 容器卷 `mysql-data` | `scripts/backup.sh` 里 `mysqldump` |
| 上传文件 | 容器卷 `uploads-data`（`FOLIO_STORAGE=local` 时） | `docker compose cp app:/app/data/uploads` |
| 对象存储媒体 | 七牛 bucket（`FOLIO_STORAGE=qiniu` 时） | 按 `media_manifest.json` 逐个下载到 `qiniu-media/` |
| 密钥 | `.env`（含 `FOLIO_SECRET`） | 打进备份包的 `env.backup` |

> **最容易踩的坑**：生产用七牛时，容器里的 `uploads/` 是空的。
> 旧版备份"成功"产出的包只有数据库和空目录，恢复出来是一个没有图的站。
> 现在备份会先查 `images`/`media_assets` 两表生成清单，再把七牛文件下载下来；
> 任何一条下不到都会在结尾以退出码 2 失败，systemd / 监控能看见。

## 备份

```bash
./scripts/backup.sh                 # 本地包 → backups/folio-<时间>.tar.gz
./scripts/offsite-backup.sh         # 再加一层：加密后上传阿里云 OSS
```

包内结构：

```
folio.sql               # 数据库
media_manifest.json     # 媒体清单：id / provider / path / url / downloaded
qiniu-media/<path>      # 实际下载的七牛文件（与 bucket 同路径）
uploads/<path>          # 本地上传（local 模式）
env.backup              # 含 FOLIO_SECRET
```

私有读 bucket 的下载会 401/403，这时用 qshell 按清单补：

```bash
# 从 media_manifest.json 抽出 path 列，逐行下载
jq -r '.[].path' media_manifest.json | sed '/^$/d' > /tmp/keys.txt
qshell qdownload -c 4 qdownload.conf qiniu-media/ < /tmp/keys.txt
```

## 恢复

1. **先停应用**，避免恢复过程中有人写入：

   ```bash
   docker compose stop app
   ```

2. 解包并恢复数据库：

   ```bash
   mkdir -p /tmp/restore && tar -xzf backups/latest.tar.gz -C /tmp/restore
   docker compose up -d db
   docker compose exec -T db sh -c 'exec mysql -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE"' < /tmp/restore/folio.sql
   ```

3. 恢复媒体：

   - local 模式：`docker compose cp /tmp/restore/uploads/. app:/app/data/uploads/`
   - 七牛：把 `qiniu-media/` 按原路径传回 bucket
     （`qshell rput <bucket> <key> <本地文件>`），或直接从 bucket 原有副本恢复。

4. 恢复 `.env`（若换机）：`/tmp/restore/env.backup` → 项目根 `.env`，权限 `600`。
   `FOLIO_SECRET` 必须与备份时一致，否则加密的 AI Key / 七牛密钥解不开。

5. 启动并验证：

   ```bash
   docker compose up -d app
   curl -fsS https://folio.weijia.asia/api/health
   # 打开一篇文章详情，确认正文与配图都在
   ```

## 校验（恢复演练）

恢复后跑一遍：

```bash
jq '[.[] | select(.downloaded != true)] | length' media_manifest.json   # 应为 0
ls qiniu-media | wc -l                                                  # 与清单条数一致
```

`downloaded` 不是 `true` 的条目就是恢复后缺图的位置，对着 `media_manifest.json`
逐条补，不要凭印象。
