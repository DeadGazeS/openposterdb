"""HTTP front of the text check: POST /check, GET /health. Standard library only."""
import base64
import json
import logging
import os
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from PIL import Image, UnidentifiedImageError

import check
from engine import BadImage, Engine, TimeCap

log = logging.getLogger("ocr")
MAX_BODY = 32 << 20  # a base64 poster is a few MB
# Checks that may hold a body and a decoded image at once. The app sends one
# job at a time; the slots bound memory if anything else connects.
SLOTS = threading.BoundedSemaphore(2)

engine = None


class Handler(BaseHTTPRequestHandler):
    # Socket timeout (seconds) for every read and write. A client that sends
    # Content-Length and then stalls would otherwise hold a slot forever: the
    # read raises instead, and do_POST's finally frees the slot.
    timeout = 15

    def _send(self, status, body):
        raw = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path != "/health":
            return self._send(404, {"error": "not found"})
        self._send(200, {"ok": True, "animetext": engine.animetext, "models_loaded": engine.loaded,
                         "version": check.CHECK_VERSION,
                         "versions": {p: check.version_for(p) for p in check.PROFILES}})

    def do_POST(self):
        if self.path != "/check":
            return self._send(404, {"error": "not found"})
        slots = SLOTS
        if not slots.acquire(blocking=False):
            # The body is left unread: close the connection after answering.
            self.close_connection = True
            return self._send(503, {"error": "busy", "busy": True})
        try:
            self._check()
        finally:
            slots.release()

    def _check(self):
        try:
            n = int(self.headers.get("Content-Length", "0"))
            if n <= 0 or n > MAX_BODY:
                return self._send(413 if n > MAX_BODY else 400, {"error": "bad body size"})
            req = json.loads(self.rfile.read(n))
            data = base64.b64decode(req["image"], validate=True)
            # null counts as empty: a title without known names is a box-only check.
            langs = [str(x) for x in req.get("langs") or []][:8]
            titles = [str(x) for x in req.get("titles") or []][:40]
            profile = check.profile_of(req.get("profile"))
            if profile is None:
                raise ValueError("unknown profile")
        except (ValueError, KeyError, TypeError):
            return self._send(400, {"error": "expected JSON {image: base64, langs: [], titles: [], profile: anime|general}"})
        try:
            self._send(200, engine.check(data, langs, titles, profile=profile))
        except (UnidentifiedImageError, Image.DecompressionBombError, BadImage) as e:
            # Not an image, a cut-off one, or one with an absurd pixel count: the same bytes
            # fail again, so 422 (the app waits a day before it asks again).
            log.info("poster refused: %s", e)
            self._send(422, {"error": "not a usable image"})
        except TimeCap as e:
            # 503 + "capped": the app retries later and shows a "too slow" warning.
            log.warning("check gave up: %s", e)
            self._send(503, {"error": "time cap", "capped": True})
        except Exception as e:
            log.exception("check failed")
            self._send(500, {"error": "check failed"})

    def log_message(self, fmt, *args):
        log.debug(fmt, *args)


def animetext_enabled(environ):
    """OCR_ANIMETEXT_ENABLED=true (or 1 / yes) switches on the AnimeText detector."""
    return environ.get("OCR_ANIMETEXT_ENABLED", "").strip().lower() in ("1", "true", "yes")


def main():
    global engine
    logging.basicConfig(level=os.environ.get("LOG_LEVEL", "INFO"))
    animetext = animetext_enabled(os.environ)
    engine = Engine(os.environ.get("OCR_MODELS_DIR", "/models") if animetext else None)
    port = int(os.environ.get("PORT", "8000"))
    log.info("text check listening on :%d (AnimeText %s)", port, "on" if engine.animetext else "off")
    ThreadingHTTPServer(("", port), Handler).serve_forever()


if __name__ == "__main__":
    main()
