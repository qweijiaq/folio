#!/usr/bin/env bash
# 完全无外部依赖的体验模式：进程内 SQLite + 演示数据 + 前端开发服务器。
set -euo pipefail
cd "$(dirname "$0")/.."

export FOLIO_DB_DRIVER=memory
export FOLIO_DEMO=1
export FOLIO_REDIS_ADDR=""
export FOLIO_NO_ENV=1

# Mock 模式启动计时：从「敲命令」到「/api/health 通过」的实测秒数。
# 这个数字服务起来才知道，所以后台等 health 通过后写进 .run/demo-boot，
# 由 Go 在站点信息里懒读；首页据此显示，非 demo 永远不显示。
mkdir -p .run
rm -f .run/demo-boot
START_NS=$(date +%s%N 2>/dev/null || echo 0)
(
  for _ in $(seq 1 120); do
    if curl -sf -m 1 http://localhost:8080/api/health >/dev/null 2>&1; then
      END_NS=$(date +%s%N 2>/dev/null || echo "$START_NS")
      if [ "$START_NS" != "0" ]; then
        SECONDS_ELAPSED=$(( (END_NS - START_NS) / 1000000000 ))
        [ "$SECONDS_ELAPSED" -lt 1 ] && SECONDS_ELAPSED=1
        echo "$SECONDS_ELAPSED" > .run/demo-boot
        echo "本次从命令到可用：${SECONDS_ELAPSED} 秒（不含前端构建）"
      fi
      exit 0
    fi
    sleep 1
  done
) &

exec ./dev.sh
