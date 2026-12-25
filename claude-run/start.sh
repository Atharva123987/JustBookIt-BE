#!/usr/bin/env bash
# Start the full JustBookIt QA stack with dummy data. Idempotent.
# Assumes repos at /home/user/justbookit-{be,ai-layer,fe}. Logs in /tmp/jbi-*.log
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
docker ps >/dev/null 2>&1 || { (sudo -n dockerd >/tmp/jbi-dockerd.log 2>&1 &); for i in $(seq 30); do docker ps >/dev/null 2>&1 && break; sleep 1; done; }
docker ps -a --format '{{.Names}}' | grep -qx jbi-mongo || docker run -d --name jbi-mongo -p 27017:27017 mongodb/mongodb-atlas-local:8.0 >/dev/null
docker start jbi-mongo >/dev/null
# Stripe can't be reached from the cloud; stripe-mock answers its API locally.
docker ps -a --format '{{.Names}}' | grep -qx jbi-stripe || docker run -d --name jbi-stripe -p 12111:12111 stripe/stripe-mock:latest >/dev/null
docker start jbi-stripe >/dev/null
for i in $(seq 60); do [ "$(docker inspect -f '{{.State.Health.Status}}' jbi-mongo)" = healthy ] && break; sleep 2; done
docker exec -i -e JBI_BULK_MOVIES="${JBI_BULK_MOVIES:-0}" -e JBI_MISSING_SHOWS="${JBI_MISSING_SHOWS:-0}" -e JBI_EMBED_DIMS="$([ "${JBI_REAL_LLM:-0}" = 1 ] && echo 2048 || echo 16)" jbi-mongo mongosh --quiet ticket-booking-system < $HERE/seed.js
for f in /tmp/jbi-be.pid /tmp/jbi-ai.pid; do [ -f $f ] && kill $(cat $f) 2>/dev/null || true; done; sleep 1
# Build a throwaway copy of the backend with the QA Stripe override added.
rm -rf /tmp/jbi-be-build && cp -r /home/user/justbookit-be /tmp/jbi-be-build && rm -rf /tmp/jbi-be-build/.git /tmp/jbi-be-build/claude-run
cp $HERE/qa_stripe_override.go.tmpl /tmp/jbi-be-build/qa_stripe_override.go
(cd /tmp/jbi-be-build && go build -o /tmp/jbi-be .)
# GET /movie embeds searchText itself. Real-LLM mode passes OPENROUTER_API_KEY / EMBEDDING_MODEL through;
# stub mode blanks the key so the backend stays text-only (the stub's 16-dim index can't take real vectors).
BE_EMBED_KEY="$([ "${JBI_REAL_LLM:-0}" = 1 ] && echo "${OPENROUTER_API_KEY:-}" || echo "")"
OPENROUTER_API_KEY="$BE_EMBED_KEY" PORT=8080 MONGO_URI="mongodb://localhost:27017/?directConnection=true" STRIPE_SECRET=sk_test_123 QA_STRIPE_API_BASE=http://localhost:12111 nohup /tmp/jbi-be >/tmp/jbi-be.log 2>&1 & echo $! > /tmp/jbi-be.pid
cd /home/user/justbookit-ai-layer
[ -d /tmp/jbi-venv ] || python3 -m venv /tmp/jbi-venv
/tmp/jbi-venv/bin/pip install -q -r requirements.txt
if [ "${JBI_REAL_LLM:-0}" = 1 ]; then
  # Real OpenRouter LLM + embeddings (needs OPENROUTER_API_KEY, LLM_MODEL, EMBEDDING_MODEL in the env and openrouter.ai reachable).
  BACKEND_URL=http://localhost:8080 nohup /tmp/jbi-venv/bin/python -m uvicorn main:app --host 0.0.0.0 --port 3000 >/tmp/jbi-ai.log 2>&1 & echo $! > /tmp/jbi-ai.pid
else
  BACKEND_URL=http://localhost:8080 OPENROUTER_API_KEY=stub LLM_MODEL=stub EMBEDDING_MODEL=stub nohup /tmp/jbi-venv/bin/python -I $HERE/llm_stub.py >/tmp/jbi-ai.log 2>&1 & echo $! > /tmp/jbi-ai.pid
fi
for i in $(seq 30); do curl -sf localhost:3000/ai/health >/dev/null && curl -s -o /dev/null localhost:8080/movie && break; sleep 1; done
echo "BE  :8080 -> $(curl -s 'localhost:8080/movie?pageSize=1' | head -c 120)"
echo "AI  :3000 -> $(curl -s localhost:3000/ai/health)"
