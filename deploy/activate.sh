#!/usr/bin/env bash
set -euo pipefail
umask 077
base=/home/admin/framepick
release=$(cd "$(dirname "$0")" && pwd -P)
[[ "$release" == "$base"/releases/* ]]
test -x "$release/framepick"
test -f "$release/web/index.html"
test -s "$base/private/deepseek.key"
test "$(stat -c %a "$base/private/deepseek.key")" = 600
previous=$(readlink -f "$base/current" || true)
if [[ -f /etc/systemd/system/framepick.service && ! -e "$base/current/framepick" ]]; then
  echo 'Another service already owns framepick.service' >&2
  exit 1
fi
activate() {
  ln -s "$1" "$base/current.$$"
  mv -Tf "$base/current.$$" "$base/current"
  sudo -n install -o root -g root -m 0644 "$1/framepick.service" /etc/systemd/system/framepick.service
  sudo -n systemctl daemon-reload
  sudo -n systemctl enable framepick.service
  sudo -n systemctl restart framepick.service
  for _ in {1..15}; do
    sleep 1
    if curl -fsS --max-time 3 http://127.0.0.1:8787/api/health 2>/dev/null | grep -q '"service":"framepick"'; then
      sudo -n systemctl is-active framepick.service
      return
    fi
  done
  return 1
}
if ! activate "$release"; then
  if [[ "$previous" == "$base"/releases/* && -x "$previous/framepick" && "$previous" != "$release" ]]; then
    activate "$previous"
  fi
  exit 1
fi
