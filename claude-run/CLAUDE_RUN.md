# Harness lives in JustBookIt-BE/claude-run. A run copies this folder to /home/user/claude-run and runs it from there.
# CLAUDE_RUN.md: running JustBookIt on dummy data for QA

This is how the weekday scheduled run (and any Claude session) starts the real JustBookIt app on a throwaway test database. **Keep this file up to date**: if a change in any repo alters how a service starts (new env var, port, dependency, collection, seed data, build step), update this file and the scripts in `claude-run/` in the same run, and say so in the PR description.

Last verified: 2026-12-21, stub mode: full web-app flow (search → showtimes → seat map → book → pay link → webhook → show my booking) at 360/420/1280px with the `claude-run/ui-qa/` Playwright scripts. Earlier: 2026-12-17, stub mode with `JBI_MISSING_SHOWS=1`: AI layer `scripts/add_missing_shows.py` run against the dummy DB, shows API, seats intent, booking. Earlier: 2026-12-16, real-LLM mode with `JBI_BULK_MOVIES=105`: backend `GET /movie?searchText=` description search, embeddings job over 108 movies, AISLE booking. Earlier: 2026-12-15, stub mode and real-LLM mode both start. Earlier: 2026-12-11, full chat flow in the web app.

## What runs where

| Piece | How | Port |
|---|---|---|
| MongoDB (dummy data, with Atlas Vector Search) | Docker `mongodb/mongodb-atlas-local:8.0`, container `jbi-mongo` | 27017 |
| Stripe API stand-in | Docker `stripe/stripe-mock`, container `jbi-stripe` | 12111 |
| Backend (JustBookIt-BE) | `go build` of a throwaway copy plus `claude-run/qa_stripe_override.go.tmpl` (copied in as qa_stripe_override.go) | 8080 |
| AI layer (JustBookIt-AI-layer) | real code, run through `claude-run/llm_stub.py` (OpenRouter stub) | 3000 |
| Web app (JustBookIt-FE) | `expo export -p web` served by `python -m http.server` | 8081 |

Cloud sessions can't reach `openrouter.ai` or `api.stripe.com`, so those two are stubbed **outside the repos**. Never commit the stub files into a repo.

- `llm_stub.py` patches `requests.post` for openrouter.ai only. Intent extraction is keyword based (see `extract()`): "find/search/movie/about" → `search_all_movies`, "showtime/timing/timetable" → `movie_show_timetable` (the app's movie-card tap sends "show movie timetable"; "timetable" was added 2026-12-21, before that the tap fell through to search), "seat" → `query_seats`, "book/reserve" → `book_movie`, "my booking" → `get_booking`, seat codes like `A1` and "3 seats" are pulled out. Embeddings are a 16-dim hash. Replies are a fixed stub sentence. If a task changes the LLM prompt or the JSON it expects, update `extract()` to match, and test LLM-dependent behaviour with unit tests that mock the LLM.
- `qa_stripe_override.go.tmpl` (copied in as `qa_stripe_override.go`) points stripe-go at stripe-mock when `QA_STRIPE_API_BASE` is set. If the backend moves off `stripe-go/v79`, update the import.

## Start everything

Repos are expected at `/home/user/justbookit-be`, `/home/user/justbookit-ai-layer`, `/home/user/justbookit-fe` (checked out on the branch under test).

```bash
bash /home/user/claude-run/start.sh   # Docker, Mongo + seed, stripe-mock, backend, AI layer
bash /home/user/claude-run/web.sh     # only when the task touches the frontend
```

Options (env vars for `start.sh`):
- `JBI_REAL_LLM=1`: run the AI layer against the real OpenRouter LLM and embeddings instead of `llm_stub.py`, and build the vector index with 2048 dims (nvidia/nemotron-3.5-embed-1b). Needs `OPENROUTER_API_KEY`, `LLM_MODEL`, `EMBEDDING_MODEL` in the environment and openrouter.ai reachable (true for this environment since 2026-12-15; check with `curl -s -o /dev/null -w '%{http_code}' https://openrouter.ai/api/v1/models`). Use it for anything that depends on real similarity scores or real intent extraction.
- Backend embeddings: since 2026-12-16 `GET /movie?searchText=` embeds the search text in the backend (env `OPENROUTER_API_KEY`, `EMBEDDING_MODEL`, optional `EMBEDDING_API_URL`). In real-LLM mode `start.sh` passes the key through; in stub mode it blanks the key so the backend falls back to text-only search (real vectors don't fit the stub's 16-dim index).
- `JBI_MISSING_SHOWS=1`: add "QA No Shows" (no shows) and "QA Past Only" (one past show only), for testing `scripts/add_missing_shows.py` with `MONGO_URI="mongodb://localhost:27017/?directConnection=true"` (pass `--journal /tmp/...` so the repo checkout stays clean). The script needs `pymongo python-dotenv` (`pip install` them for the system python, or use `/tmp/jbi-venv`).
- `JBI_BULK_MOVIES=N`: add N filler movies ("QA Filler 001"...) with no shows, e.g. 105 to test paging past 100 movies.

The real MongoDB (Atlas, `MONGO_URI` in the env) is still not reachable from the cloud: SRV DNS lookups fail (rechecked 2026-12-18: `The DNS query name does not exist: _mongodb._tcp...`). Real-DB tasks need a run on Atharva's machine.

`start.sh` is idempotent and **wipes and re-seeds** the test database each time (`claude-run/seed.js`). Run it again after every backend or AI-layer change. Logs: `/tmp/jbi-be.log`, `/tmp/jbi-ai.log`, `/tmp/jbi-export.log`.

After seeding, generate movie embeddings once so description search works:
```bash
curl -s -X PATCH localhost:3000/ai/embeddings
```

## Dummy data (seed.js)

- 3 movies: Dune: Part Two, Inception, Interstellar.
- 3 theatres: two within 10 km of the backend's hard-coded user location (19.2151, 72.8405), one in Pune (must never appear in nearby results).
- Shows tomorrow and the day after at 18:00 and 21:00 per movie per theatre, formats rotating 2D / 3D / IMAX / 4DX, 8 rows (A–H) × 12 seats, A–B VIP, aisles after seat 3 and 8 and after row B.
- One past show (must not appear as upcoming) and one nearly full show (only A1, A2 free) for edge cases.
- One show (Dune, Test Cinema Near, the day after tomorrow at 18:00) has an `AISLE` seat inside row C after C3, so C4 is the 5th array element. Booking C4 must reserve the seat numbered C4.
- Add any new fixtures a task needs to `seed.js` rather than inserting by hand, so later runs keep them.

## Testing

Every AI request needs headers `Authorization: Bearer test` and `X-Device-Id: <any id>`. Use a fresh device id per scenario so conversation state doesn't leak between tests.

```bash
H=(-H "Authorization: Bearer test" -H "X-Device-Id: qa-$RANDOM" -H "Content-Type: application/json")
curl -s -X POST "${H[@]}" "localhost:3000/ai/query?q=find%20a%20movie%20about%20dreams"
curl -s -X POST "${H[@]}" "localhost:3000/ai/query?q=showtimes" -d '{"movieId":"<id>"}'
curl -s -X POST "${H[@]}" "localhost:3000/ai/query?q=seats"     -d '{"showId":"<id>"}'
curl -s -X POST "${H[@]}" "localhost:3000/ai/query?q=book"      -d '{"showId":"<id>","seatNumbers":["A5","A6"]}'
```

- Backend directly: `curl localhost:8080/movie?searchText=Inception`, `curl localhost:8080/movie/<movieId>/shows`.
- Inspect the DB: `docker exec -i jbi-mongo mongosh --quiet ticket-booking-system --eval 'db.booking.find().toArray()'`.
- Stripe webhook (verified working): `curl -X POST localhost:8080/webhook/stripe -H 'Content-Type: application/json' -d '{"type":"checkout.session.completed","data":{"object":{"client_reference_id":"<booking_id>","payment_status":"paid"}}}'` marks the booking confirmed. If a task adds signature checking, sign the payload with the test secret you configure in `start.sh`.
- Web app UI: `NODE_PATH=$(npm root -g) node /home/user/claude-run/web_smoke.cjs` drives Chrome (`/usr/bin/google-chrome`) with the globally installed Playwright, types a search and prints the page text. Copy and extend it per task; save screenshots under `/tmp/qa/`. Poster images point at example.com, which is blocked, so broken images are expected.
- UI QA scripts (2026-12-21) in `claude-run/ui-qa/`: `flow.cjs <label> <width>` (full flow + webhook, screenshots to `/tmp/qa/`), `seatmap.cjs <label> <width> normal|small|full|aisle` (seat map layout; small/full/aisle rewrite the seats response in the browser), `movies.cjs`, `buttons.cjs` (pressed/disabled feedback, Pay opens the Stripe link), `tickets.cjs`, `status.cjs` (booking status combos), `extra.cjs`; `sheet.py out.png "label=img.png" ...` makes a before/after sheet. Run with `NODE_PATH=$(npm root -g)` from any directory. Re-run `start.sh` before each script that books seats, since bookings reserve them. `api.notion.com` is blocked by the network policy, so screenshots can't be attached to Notion from here: save them under `/home/user/run-reports/YYYY-MM-DD/` and send them with the run report instead.
- Also run each repo's own checks when present: `go build ./... && go vet ./... && go test ./...` (BE), `python -m pytest` (AI layer), `npx tsc --noEmit && npm run lint` (FE).
- Since 2026-12-25 the web app must be served with `web_server.cjs` (it applies `vercel.json` like Vercel does), not `python -m http.server`: `node <claude-run>/web_server.cjs /tmp/jbi-web /home/user/justbookit-fe/vercel.json`. Payment pages: open `/payment/cancel?bookingId=<id>` or `/payment/success?bookingId=<id>`. Expiry webhook: same curl as above with `"type":"checkout.session.expired"`.
- Use the paid `EMBEDDING_MODEL=nvidia/nemotron-3.5-embed-1b` in real-LLM mode (`:free` was down on 2026-12-25, HTTP 400 "DEGRADED function"). The code sends searches as `query: ...` and movies as `passage: ...`, without which this model ranks wrongly, so run `PATCH /ai/embeddings` again after changing the model or the prefixes. Score cutoff: `VECTOR_MIN_SCORE`, default 0.55.

## Stop

```bash
for f in /tmp/jbi-be.pid /tmp/jbi-ai.pid /tmp/jbi-web.pid; do [ -f $f ] && kill $(cat $f); done
docker rm -f jbi-mongo jbi-stripe
```
Don't use `pkill -f` with these paths: it matches the calling shell's own command line and kills it.
