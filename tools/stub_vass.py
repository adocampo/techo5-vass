#!/usr/bin/env python3
"""A stub vass server: canned answers shaped like the real one, for testing
techo5-vass against the fake daemon. Posters are solid-color PNGs drawn
without PIL."""
import json, struct, zlib, time
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import urlparse, parse_qs

NOW = int(time.time())

def png(rgb, w=120, h=180):
    def chunk(tag, data):
        c = struct.pack(">I", len(data)) + tag + data
        return c + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)
    raw = b"".join(b"\x00" + bytes(rgb) * w for _ in range(h))
    return (b"\x89PNG\r\n\x1a\n"
            + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw))
            + chunk(b"IEND", b""))

POSTERS = {"/library/585/thumb.jpg": png((180, 30, 30)),
           "/library/586/thumb.jpg": png((30, 90, 180)),
           "/resume/dune2.jpg": png((180, 120, 30)),
           "/resume/shogun.jpg": png((60, 150, 90)),
           "/static/trend.png": png((150, 40, 150)),
           "/static/logo.png": png((40, 150, 150))}

SEARCH = {"items": [
    {"ratingKey": "101", "title": "Dune", "year": 2021, "kind": "movie",
     "library_id": 1, "thumb": "/library/585/thumb.jpg"},
    {"ratingKey": "102", "title": "Dune: Part Two", "year": 2024, "kind": "movie",
     "library_id": 1, "thumb": "/library/586/thumb.jpg"},
    {"ratingKey": "", "title": "Dune — airing on Canal+", "kind": "live"},  # dropped
    {"ratingKey": "101", "title": "Dune (again)", "year": 2021, "kind": "movie",
     "library_id": 2, "thumb": ""},  # deduped
]}

RESUME = {"items": [
    {"kind": "movie", "title": "Dune: Part Two", "year": "2024", "show": "",
     "lib_id": 1, "rating_key": "102", "thumb": "/resume/dune2.jpg",
     "position": 5150, "duration": 10100},
    {"kind": "episode", "title": "Januaries", "year": "", "show": "Shōgun",
     "season": 1, "ep": 5, "lib_id": 1, "rating_key": "205",
     "thumb": "/resume/shogun.jpg", "position": 1800, "duration": 3600},
]}

CHANNELS = {"items": [
    {"title": "La 1", "number": 1, "src_id": 1, "channel_id": 10, "logo_id": 5},
    {"title": "Antena 3", "number": 4, "src_id": 1, "channel_id": 11, "logo_id": 6},
    {"title": "TV3", "number": 25, "src_id": 1, "channel_id": 12, "logo_id": 7},
    {"title": "laSexta", "number": 26, "src_id": 1, "channel_id": 13, "logo_id": 8},
    {"title": "La 2", "number": 2, "src_id": 1, "channel_id": 14, "logo_id": 9},
]}

EPG = {"channels": {
    "10": {"now": {"title": "Telediario La 1", "sub_title": "Edición noche",
                   "start": time.strftime("%Y-%m-%dT%H:%M:%S+00:00", time.gmtime(NOW - 900)),
                   "end": time.strftime("%Y-%m-%dT%H:%M:%S+00:00", time.gmtime(NOW + 2700))}},
    "11": {"now": {"title": "Espejo Público", "sub_title": "",
                   "start": time.strftime("%Y-%m-%dT%H:%M:%S+00:00", time.gmtime(NOW - 3600)),
                   "end": time.strftime("%Y-%m-%dT%H:%M:%S+00:00", time.gmtime(NOW + 1200))}},
}}

# The home's sections as GET /api/discover answers them: one row per kind of
# action (plex play with a position, darr, plugin, file, darrvod, search)
# and both kinds of poster address (a path on the server, an absolute URL).
DISCOVER = {"sections": [
    {"id": "cont", "title_key": "cont", "items": [
        {"title": "Dune: Part Two", "subtitle": "2024",
         "poster_url": "/api/plex/image/1?path=/resume/dune2.jpg",
         "progress": 0.51,
         "action": {"type": "play", "start": 5150,
                    "target": {"kind": "plex", "lib_id": 1, "rating_key": "102"}}},
        {"title": "Januaries", "subtitle": "Shōgun · S1E5",
         "poster_url": "/api/plex/image/1?path=/resume/shogun.jpg",
         "progress": 0.5,
         "action": {"type": "play", "start": 1800,
                    "target": {"kind": "plex", "lib_id": 1, "rating_key": "205"}}},
    ]},
    {"id": "nowon", "title_key": "tvnow", "items": [
        {"title": "Telediario La 1", "subtitle": "La 1 · 21:00",
         "poster_url": "/api/darr/1/logo/5",
         "action": {"type": "play", "target": {"kind": "darr", "src_id": 1, "channel_id": 10}}},
        {"title": "Directo al grano", "subtitle": "La 1 · 17:50",
         "poster_url": "http://127.0.0.1:8399/static/logo.png",
         "action": {"type": "play", "target": {"kind": "plugin", "provider": "tve_live", "ref": "la1"}}},
    ]},
    {"id": "recent", "title_key": "recent", "items": [
        {"title": "Un hijo", "subtitle": "2026",
         "poster_url": "http://127.0.0.1:8399/static/trend.png",
         "action": {"type": "play", "start": 0,
                    "target": {"kind": "file", "src_id": 8, "path": "A Son (2026)/A Son (2026).mkv"}}},
        {"title": "Kill Bill: Volumen 1", "subtitle": "2003",
         "poster_url": "/api/plex/image/1?path=/library/585/thumb.jpg",
         "action": {"type": "play", "start": 0,
                    "target": {"kind": "darrvod", "src_id": 3, "ctype": "movie", "uuid": "abc"}}},
    ]},
    {"id": "trending", "title_key": "trending", "items": [
        {"title": "Dune: Parte tres", "subtitle": "2026 · Movie",
         "poster_url": "http://127.0.0.1:8399/static/trend.png",
         "action": {"type": "search", "query": "dune"}},
        {"title": "Vengadores: Doomsday", "subtitle": "2026 · Movie",
         "poster_url": "",  # a row with no picture: words alone
         "action": {"type": "search", "query": "dune"}},
    ]},
]}

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass

    def do_GET(self):
        u, q = urlparse(self.path), parse_qs(urlparse(self.path).query)
        body = None
        for path, pic in POSTERS.items():
            if path in (q.get("path", [""])[0] if "path" in q else u.path):
                body = pic
        if u.path == "/api/search":
            body = json.dumps(SEARCH).encode()
        elif u.path == "/api/discover":
            body = json.dumps(DISCOVER).encode()
        elif u.path == "/api/watch/resume":
            body = json.dumps(RESUME).encode()
        elif u.path == "/api/tv/channels":
            body = json.dumps(CHANNELS).encode()
        elif u.path.startswith("/api/darr/") and u.path.endswith("/epg"):
            body = json.dumps(EPG).encode()
        elif u.path.startswith("/api/darr/"):
            body = png((200, 200, 60), 120, 60)
        if body is None:
            self.send_response(404); self.end_headers(); return
        self.send_response(200)
        self.send_header("Content-Type", "image/png" if not body.startswith(b"{") else "application/json")
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        n = int(self.headers.get("content-length", 0))
        req = json.loads(self.rfile.read(n) or b"{}")
        print("PLAY:", json.dumps(req), flush=True)
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(b'{"ok": true}')

HTTPServer(("127.0.0.1", 8399), H).serve_forever()
