#!/usr/bin/env bash
# Build the Expo web app against the local AI layer and serve it on :8081.
# Run after start.sh. Re-run after any frontend change.
set -euo pipefail
cd /home/user/justbookit-fe
[ -d node_modules ] || npm ci --no-audit --no-fund >/tmp/jbi-npm.log 2>&1
rm -rf /tmp/jbi-web
EXPO_PUBLIC_API_URL=http://localhost:3000 npx expo export -p web --output-dir /tmp/jbi-web >/tmp/jbi-export.log 2>&1
[ -f /tmp/jbi-web.pid ] && kill "$(cat /tmp/jbi-web.pid)" 2>/dev/null || true
nohup python3 -m http.server 8081 -d /tmp/jbi-web >/tmp/jbi-web.log 2>&1 & echo $! > /tmp/jbi-web.pid
sleep 1; curl -sf -o /dev/null localhost:8081/ && echo "Web app on http://localhost:8081"
