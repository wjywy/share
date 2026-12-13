#!/usr/bin/env bash
# Resolve project-local tools without modifying the user's shell configuration.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
if [ -x "$root/.tools/go/bin/go" ]; then export PATH="$root/.tools/go/bin:$PATH"; fi
if ! node -e 'process.exit(Number(process.versions.node.split(".")[0])>=22?0:1)' 2>/dev/null; then
  for candidate in "$HOME"/.nvm/versions/node/v{22,24,26}.*/bin; do
    if [ -x "$candidate/node" ]; then export PATH="$candidate:$PATH"; fi
  done
fi
command -v go >/dev/null || { echo "请安装 Go 1.26 或更新版本"; exit 1; }
command -v npm >/dev/null || { echo "请安装 Node.js 22.12 或更新版本"; exit 1; }
if [ ! -x web/node_modules/.bin/vite ]; then (cd web && npm ci); fi
