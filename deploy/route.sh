#!/usr/bin/env bash
set -euo pipefail
umask 077
dir=/home/admin/framepick/backup
config=/home/admin/caddy/Caddyfile
before="$dir/Caddyfile.$(date +%Y%m%d%H%M%S)"
candidate="$before.candidate"
curl -fsS http://127.0.0.1:8787/api/health | grep -q '"service":"framepick"'
test "$(grep -c '  redir /tool/music /tool/music/ 308' "$config")" = 1
if grep -Fq '/tool/share' "$config"; then
  echo 'Route already present. No changes made.'
  exit 1
fi
cp "$config" "$before"
awk '/^  redir \/tool\/music \/tool\/music\/ 308/ {
  print "  redir /tool/share /tool/share/ 308"
  print "  handle_path /tool/share/* {"
  print "    reverse_proxy 127.0.0.1:8787"
  print "  }"
  print ""
} {print}' "$before" > "$candidate"
grep -Fq 'handle_path /tool/share/*' "$candidate"
sudo -n docker exec -i caddy caddy validate --config - --adapter caddyfile < "$candidate" > "$before.validation" 2>&1
cmp -s "$before" "$config"
reload() {
  sudo -n docker exec caddy caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile >> "$before.reload" 2>&1
}
rollback() {
  cat "$before" > "$config"
  reload
}
trap rollback ERR
# Single-file bind mount requires keeping the same inode.
cat "$candidate" > "$config"
reload
curl -fsS --retry 2 --max-time 12 https://a2a-platform.com/tool/share/api/health | grep -q '"service":"framepick"'
curl -fsS --max-time 12 https://a2a-platform.com/tool/music/api/health -o /dev/null
curl -fsS --max-time 12 https://a2a-platform.com/ -o /dev/null
trap - ERR
echo "Verified. Backup at $before"
