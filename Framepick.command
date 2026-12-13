#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
url="http://127.0.0.1:${PORT:-8787}"
ready() {
  curl --max-time 4 -fsS "$url/api/status" 2>/dev/null | grep -q '"visionModel"'
}
if ready; then
  open "$url"
  exit 0
fi
(
  for ((i=0; i<180; i++)); do
    if ready; then open "$url";exit 0;fi
    sleep 1
  done
) &
opener=$!
trap 'kill "$opener" 2>/dev/null || true' EXIT
echo "正在启动 Framepick，关闭窗口或按 Control+C 可停止服务。"
./start.sh
