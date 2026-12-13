#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "$0")/env.sh"
(cd web && npm run build)
./scripts/linux.sh
mkdir -p .tools/release/web
rsync -a --delete web/dist/ .tools/release/web/
COPYFILE_DISABLE=1 tar --format ustar -czf .tools/framepick-linux.tar.gz -C "$PWD/.tools/release" framepick -C "$PWD/deploy" activate.sh framepick.service route.sh -C "$PWD/.tools/release" web
shasum -a 256 .tools/framepick-linux.tar.gz
