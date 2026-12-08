#!/usr/bin/env bash
# 全站备份：MySQL 导出 + 本地上传目录 + 对象存储媒体（清单 + 实际下载）+ .env。
#
# 为什么不是只 cp uploads/：生产用七牛存图，容器内 /app/data/uploads 是空的。
# 旧版备份会"成功"产出一个不含任何图片的包，恢复后就是一个没配图的站。
# 现在：
#   1. 从 images / media_assets 两表生成 media_manifest.json（无论哪种存储都有）；
#   2. provider=qiniu 的条目按原 Path 逐个下载到 qiniu-media/，下载失败的条目
#      在清单里标 downloaded=false，并在结尾以非零码退出——备份"看起来成功"最危险；
#   3. 对象存储是私有读时下载会 401/403，同样按失败处理并提示改用 qshell 同步。
# 恢复方法见 docs/BACKUP.md。
set -euo pipefail

# 出错时打印出错的行号与命令：旧版在 set -e 下静默退出，systemd 日志只剩
# 「媒体条目：28」最后一行，完全看不出死在哪。ERR trap 让失败可定位。
trap 'code=$?; echo "备份失败：第 ${LINENO} 行（退出码 $code）" >&2' ERR

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

DEST="${BACKUP_DIR:-$ROOT/backups}"
KEEP_DAYS="${BACKUP_KEEP_DAYS:-14}"
STAMP="$(date +%Y%m%d-%H%M%S)"
mkdir -p "$DEST"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "导出 MySQL…"
docker compose exec -T db sh -c 'exec mysqldump -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" --single-transaction --routines --triggers --no-tablespaces "$MYSQL_DATABASE"' > "$TMP/folio.sql"

echo "复制上传目录…"
if ! docker compose cp app:/app/data/uploads "$TMP/uploads" >/dev/null 2>&1; then
  mkdir -p "$TMP/uploads"
  echo "提示：没有读取到本地上传目录（可能使用对象存储，见下方媒体清单）。"
fi

echo "生成媒体清单…"
# JSON_ARRAYAGG 在空表时返回 NULL，COALESCE 兜底成 []，保证清单始终是合法 JSON。
docker compose exec -T db sh -c 'exec mysql -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" --batch --raw --skip-column-names "$MYSQL_DATABASE"' > "$TMP/media_manifest.json" <<'SQL'
SELECT COALESCE(JSON_ARRAYAGG(entry), '[]') FROM (
  SELECT JSON_OBJECT('source','images','id',id,'filename',filename,'provider',provider,
                     'path',path,'url',url,'mime',mime,'size',size) AS entry
  FROM images
  UNION ALL
  SELECT JSON_OBJECT('source','media_assets','id',id,'title',title,'provider',provider,
                     'path',path,'url',file_url,'mime',mime_type,'size',size) AS entry
  FROM media_assets
) t;
SQL

MEDIA_TOTAL="$(python3 -c 'import json,sys;print(len(json.load(open(sys.argv[1]))))' "$TMP/media_manifest.json" 2>/dev/null || echo 0)"
echo "媒体条目：$MEDIA_TOTAL"

# 取配置的两条来源：
#   1) .env —— 部署级覆盖（FOLIO_QINIU_DOMAIN 可显式钉住对外域名）；
#   2) storage_settings 表 —— 后台「存储设置」里真正生效的七牛配置。
# 旧实现只读 .env：但这个站点的七牛域名是在后台填进数据库的，.env 里没有该键，
# 加上 get_env 用 grep 取值、grep 无匹配返回 1，在 set -euo pipefail 下整段脚本
# 直接静默退出——备份连续多日「看起来跑过、实则每次都在媒体清单后失败」。
# 这里 get_env 显式 `|| true` 兜住返回码；域名再多一层数据库兜底。
get_env() {
  if [ -f .env ]; then
    grep -E "^$1=" .env | tail -n 1 | cut -d= -f2- | tr -d '\r' || true
  fi
}

# 从数据库读当前启用的七牛域名（后台设置的真实来源）。读不到返回空串，不致命。
db_qiniu_domain() {
  docker compose exec -T db sh -c \
    'exec mysql -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" --batch --raw --skip-column-names "$MYSQL_DATABASE"' 2>/dev/null <<'SQL' || true
SELECT COALESCE(NULLIF(qiniu_domain, ''), '') FROM storage_settings WHERE provider = 'qiniu' ORDER BY id DESC LIMIT 1;
SQL
}

REMOTE_DOMAIN="$(get_env FOLIO_QINIU_DOMAIN)"
if [ -z "$REMOTE_DOMAIN" ]; then
  REMOTE_DOMAIN="$(db_qiniu_domain | tr -d '\r' | head -n 1)"
fi
REMOTE_DOMAIN="${REMOTE_DOMAIN%/}"
MISSING=0

if [ "$MEDIA_TOTAL" -gt 0 ]; then
  mkdir -p "$TMP/qiniu-media"
  if [ -z "$REMOTE_DOMAIN" ]; then
    echo "警告：有 $MEDIA_TOTAL 条媒体，但 .env 与 storage_settings 都没读到七牛域名，无法下载二进制。" >&2
    echo "      请在后台「存储设置」填写七牛绑定域名，或在本环境 .env 设置 FOLIO_QINIU_DOMAIN。" >&2
    MISSING="$MEDIA_TOTAL"
  else
    echo "下载对象存储媒体（$REMOTE_DOMAIN）…"
    # python 负责遍历与落盘，curl 负责传输；失败条目不是 fatal，最后统一判定。
    MEDIA_MANIFEST="$TMP/media_manifest.json" MEDIA_DIR="$TMP/qiniu-media" MEDIA_DOMAIN="$REMOTE_DOMAIN" \
      python3 - <<'PY'
import json, os, pathlib, subprocess

manifest_path = os.environ['MEDIA_MANIFEST']
root = pathlib.Path(os.environ['MEDIA_DIR'])
domain = os.environ['MEDIA_DOMAIN'].rstrip('/')

items = json.load(open(manifest_path))
ok = fail = 0
for item in items:
    key = (item.get('path') or '').strip()
    if not key:
        item['downloaded'] = False
        fail += 1
        continue
    dest = root / key.lstrip('/')
    dest.parent.mkdir(parents=True, exist_ok=True)
    url = f"{domain}/{key.lstrip('/')}"
    res = subprocess.run(['curl', '-fsS', '--max-time', '60', '-o', str(dest), url],
                         stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    item['downloaded'] = res.returncode == 0 and dest.is_file()
    if not item['downloaded']:
        fail += 1
    else:
        ok += 1

json.dump(items, open(manifest_path, 'w'), ensure_ascii=False, indent=1)
print(json.dumps({'downloaded': ok, 'failed': fail}))
PY
    MISSING="$(python3 -c 'import json,sys;print(sum(1 for i in json.load(open(sys.argv[1])) if not i.get("downloaded")))' "$TMP/media_manifest.json")"
    if [ "$MISSING" -gt 0 ]; then
      echo "警告：$MISSING 条媒体未能下载（私有读会 401/403）。" >&2
      echo "      私有 bucket 请用 qshell qdownload 按清单补下，见 docs/BACKUP.md。" >&2
    fi
  fi
fi

ARCHIVE="$DEST/folio-$STAMP.tar.gz"
FILES=(folio.sql uploads media_manifest.json)
if [ -d "$TMP/qiniu-media" ] && [ -n "$(ls -A "$TMP/qiniu-media" 2>/dev/null)" ]; then
  FILES+=(qiniu-media)
fi
# FOLIO_SECRET 丢失会导致已有 AI Key / 七牛密钥无法解密，必须一起备份。
if [ -f "$ROOT/.env" ]; then
  cp "$ROOT/.env" "$TMP/env.backup"
  chmod 600 "$TMP/env.backup"
  FILES+=(env.backup)
fi
tar -czf "$ARCHIVE" -C "$TMP" "${FILES[@]}"
chmod 600 "$ARCHIVE"
ln -sfn "$(basename "$ARCHIVE")" "$DEST/latest.tar.gz"

if [[ "$KEEP_DAYS" =~ ^[0-9]+$ ]] && (( KEEP_DAYS > 0 )); then
  find "$DEST" -maxdepth 1 -type f -name 'folio-*.tar.gz' -mtime +"$KEEP_DAYS" -delete
fi

echo "备份完成：$ARCHIVE"
echo "恢复数据库：tar -xzf <备份> -C /tmp && docker compose exec -T db sh -c 'exec mysql -u\"\$MYSQL_USER\" -p\"\$MYSQL_PASSWORD\" \"\$MYSQL_DATABASE\"' < /tmp/folio.sql"
echo "恢复媒体：把 qiniu-media/ 按原路径传回 bucket（或放回 uploads/），清单见 media_manifest.json。"
echo "恢复密钥：备份包内的 env.backup 含 FOLIO_SECRET，请妥善保管；丢失后加密的 AI/七牛密钥无法解密。"

# 有媒体缺失时用非零码退出：让 systemd/监控看见"备份不完整"，而不是安静地绿。
if [ "${MISSING:-0}" -gt 0 ] 2>/dev/null; then
  echo "备份不完整：$MISSING 条媒体缺失。" >&2
  exit 2
fi
