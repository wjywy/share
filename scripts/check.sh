#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "$0")/env.sh"
(cd server && go vet ./... && go test -race ./...)
cd web
npm run build
npm test
