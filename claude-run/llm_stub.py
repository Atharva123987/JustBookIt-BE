"""Run the JustBookIt AI layer with OpenRouter replaced by a deterministic stub.

Cloud sessions can't reach openrouter.ai, so QA runs the real AI layer code but
answers its LLM and embedding calls locally. Usage (from the AI layer repo):
    python -I /home/user/claude-run/llm_stub.py   # serves on :3000
Intent extraction is keyword based; see extract() for what each phrase maps to.
"""
import hashlib, json, os, re, sys
EMBED_DIMS = 16
sys.path.insert(0, os.getcwd())
import requests

_real_post = requests.post

class _Resp:
    def __init__(self, payload): self._p, self.status_code, self.text = payload, 200, json.dumps(payload)
    def json(self): return self._p
    def raise_for_status(self): pass

def embed(text):
    h = hashlib.sha256(text.lower().encode()).digest()
    return [((b / 255.0) - 0.5) for b in h[:EMBED_DIMS]]

def extract(q):
    t = q.lower().strip()
    seats = re.findall(r"\b([a-h]\d{1,2})\b", t)
    num = re.search(r"\b(\d+)\s*(?:seats?|tickets?)\b", t) or re.fullmatch(r"(\d+)", t)
    movie = None
    for name in ["dune: part two", "dune", "inception", "interstellar"]:
        if name in t: movie = name.title(); break
    if any(w in t for w in ["hi", "hello", "thanks"]) and len(t) < 15: intent = "small_talk"
    elif "booking" in t and ("my" in t or "show" in t): intent = "get_booking"
    elif any(w in t for w in ["book", "reserve"]): intent = "book_movie"
    elif "seat" in t and not seats and not num: intent = "query_seats"
    elif any(w in t for w in ["showtime", "show time", "timing", "timetable", "shows for", "when is"]): intent = "movie_show_timetable"
    elif any(w in t for w in ["movie", "film", "search", "find", "about"]): intent = "search_all_movies"
    else: intent = "unknown"
    return {"intent": intent, "movie": movie, "time": None,
            "noOfSeats": int(num.group(1)) if num else None,
            "seatNumbers": [s.upper() for s in seats] or None}

def fake_post(url, *a, **kw):
    if "openrouter.ai" not in str(url):
        return _real_post(url, *a, **kw)
    body = kw.get("json") or json.loads(kw.get("data") or "{}")
    if url.endswith("/embeddings"):
        return _Resp({"data": [{"embedding": embed(str(body.get("input", "")))}]})
    msgs = body.get("messages", [])
    system = msgs[0]["content"] if msgs else ""
    user = msgs[-1]["content"] if msgs else ""
    if "intent extraction" in system:
        content = json.dumps(extract(user))
    else:
        content = "Stub reply: here is what I found."
    return _Resp({"choices": [{"message": {"content": content}}]})

requests.post = fake_post
os.environ.setdefault("BACKEND_URL", "http://localhost:8080")
import uvicorn
uvicorn.run("main:app", host="0.0.0.0", port=int(os.environ.get("AI_PORT", "3000")))
