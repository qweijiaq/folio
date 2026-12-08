#!/usr/bin/env bash
# 备份脚本的回归测试：纯 bash，不依赖 docker / 数据库，可在 CI 直接跑。
#
# 守住一类「脚本看起来跑过、其实在中间静默退出」的缺陷——生产上曾因
# get_env 用 grep 取值、grep 无匹配返回 1，在 set -euo pipefail 下让整个备份在
# 「媒体条目：28」之后无声失败，连续多日只有监控在 36 小时后才发现。
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
fail=0
pass=0

ok() { pass=$((pass + 1)); printf '  ok   %s\n' "$1"; }
no() { fail=$((fail + 1)); printf '  FAIL %s\n' "$1" >&2; }

echo "== 语法检查 =="
for f in scripts/backup.sh scripts/offsite-backup.sh; do
  if bash -n "$ROOT/$f" 2>/dev/null; then ok "$f 语法有效"; else no "$f 语法无效"; fi
done

# 把脚本里真实的 get_env 定义抽出来，验证它在 set -euo pipefail 下
# 对「缺失的键」返回空串而不是中止脚本。
extract_get_env() {
  awk '/^get_env\(\)/{flag=1} flag{print} flag && /^}/{exit}' "$ROOT/scripts/backup.sh"
}

echo "== get_env 容错 =="
TMPDIR_TEST="$(mktemp -d)"
trap 'rm -rf "$TMPDIR_TEST"' EXIT
printf 'FOLIO_DOMAIN=example.com\nFOLIO_SECRET=abc\n' > "$TMPDIR_TEST/.env"

cat > "$TMPDIR_TEST/probe.sh" <<EOF
set -euo pipefail
cd "$TMPDIR_TEST"
$(extract_get_env)
missing="\$(get_env FOLIO_QINIU_DOMAIN)"
present="\$(get_env FOLIO_DOMAIN)"
echo "RESULT missing=[\$missing] present=[\$present]"
EOF

probe_out="$(bash "$TMPDIR_TEST/probe.sh" 2>&1)"
probe_code=$?
if [ "$probe_code" -eq 0 ] && printf '%s' "$probe_out" | grep -q 'RESULT missing=\[\] present=\[example.com\]'; then
  ok "缺失键不中断，存在的键正常返回"
else
  no "get_env 容错失败（code=$probe_code）: $probe_out"
fi

echo "== 数据库域名兜底不致命 =="
cat > "$TMPDIR_TEST/dbprobe.sh" <<'EOF'
set -euo pipefail
# 与 backup.sh 同形的兜底：docker 不可用时返回空串且不触发 set -e
db_qiniu_domain() {
  docker-absent-command-for-test exec -T db echo "SELECT 1" 2>/dev/null <<'SQL' || true
SELECT 1;
SQL
}
val="$(db_qiniu_domain | tr -d '\r' | head -n 1)"
echo "RESULT db=[$val]"
echo REACHED_END
EOF
db_out="$(bash "$TMPDIR_TEST/dbprobe.sh" 2>&1)"
db_code=$?
if [ "$db_code" -eq 0 ] && printf '%s' "$db_out" | grep -q 'REACHED_END' && printf '%s' "$db_out" | grep -q 'RESULT db=\[\]'; then
  ok "数据库不可用时返回空串并继续执行"
else
  no "数据库兜底失败（code=$db_code）: $db_out"
fi

echo
echo "通过 $pass 项，失败 $fail 项"
[ "$fail" -eq 0 ]
