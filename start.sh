#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "$0")/scripts/env.sh"
mkdir -p .tools
if [[ -z "${DEEPSEEK_API_KEY:-}" && -z "${DEEPSEEK_API_KEY_FILE:-}" && -s .data/deepseek.key ]]; then
  export DEEPSEEK_API_KEY_FILE="$PWD/.data/deepseek.key"
fi
(cd web && npm run build)
cd server
go build -o ../.tools/framepick .
exec ../.tools/framepick
