"""Runs the real models on synthetic images (no real posters in the repo).
Skipped when rapidocr is not installed."""
import base64
import io
import json
import os
import sys
import threading
import urllib.request
from http.server import ThreadingHTTPServer

import pytest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
pytest.importorskip("rapidocr")

from PIL import Image, ImageDraw, ImageFont  # noqa: E402

import server  # noqa: E402
from engine import Engine  # noqa: E402


def poster(text=None, size=80):
    img = Image.new("RGB", (600, 900))
    d = ImageDraw.Draw(img)
    for y in range(900):  # a smooth gradient: no edges that look like text
        d.line([(0, y), (600, y)], fill=(20 + y // 8, 40 + y // 12, 90))
    if text:
        d.text((40, 380), text, fill=(255, 255, 255), font=ImageFont.load_default(size=size))
    buf = io.BytesIO()
    img.save(buf, "PNG")
    return buf.getvalue()


@pytest.fixture(scope="module")
def url():
    server.engine = Engine()
    srv = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    yield "http://127.0.0.1:%d" % srv.server_address[1]
    srv.shutdown()


def post(url, body):
    req = urllib.request.Request(url + "/check", json.dumps(body).encode(), {"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        return e.code, json.load(e)


def body(img, titles=("FAIRY TAIL",)):
    return {"image": base64.b64encode(img).decode(), "langs": ["en"], "titles": list(titles)}


def test_health(url):
    with urllib.request.urlopen(url + "/health") as r:
        assert json.load(r)["ok"] is True


def test_clean_poster(url):
    status, out = post(url, body(poster()))
    assert status == 200 and out["verdict"] == "clean", out


def test_poster_with_title(url):
    status, out = post(url, body(poster("FAIRY TAIL")))
    assert status == 200 and out["verdict"] == "text", out
    assert out["max_box_pct"] >= 2 or out["title_match"] >= 90


def test_bad_requests(url):
    assert post(url, {"image": "!!!"})[0] == 400
    assert post(url, {"image": base64.b64encode(b"not an image").decode()})[0] == 422


def test_huge_image_is_refused_not_failed(url, monkeypatch):
    # A pixel count above Pillow's bomb limit is the poster's fault: 422, not 500.
    monkeypatch.setattr(Image, "MAX_IMAGE_PIXELS", 1000)
    assert post(url, body(poster()))[0] == 422


def test_time_cap_checked_after_waiting_for_the_lock(monkeypatch):
    import engine as engine_mod

    e = Engine()

    class SlowLock:
        # Gets the lock only after the whole budget is gone.
        def acquire(self, timeout=None):
            import time
            time.sleep(0.3)
            return True

        def release(self):
            pass

    e._lock = SlowLock()
    monkeypatch.setattr(e, "_paddle_boxes", lambda arr: pytest.fail("detection started after the budget ran out"))
    with pytest.raises(engine_mod.TimeCap):
        e.check(poster(), ["en"], ["FAIRY TAIL"], max_seconds=0.1)


def test_time_cap_gives_up_instead_of_running_on():
    import engine as engine_mod

    e = Engine()
    with pytest.raises(engine_mod.TimeCap):
        # Small text: below the 2 % box rule, so the check has to read it.
        e.check(poster("FAIRY TAIL", size=14), ["en"], ["FAIRY TAIL"], max_seconds=0)


def test_time_cap_answers_503(url, monkeypatch):
    import engine as engine_mod

    monkeypatch.setattr(engine_mod, "MAX_SECONDS", 0.0)
    status, out = post(url, body(poster("FAIRY TAIL", size=14)))
    assert status == 503 and out.get("capped") is True, out


def test_large_box_skips_reading(url):
    # A box >= 2 % is "text" whatever it says: no reading model is loaded for it.
    status, out = post(url, body(poster("FAIRY TAIL", size=120)))
    assert status == 200 and out["verdict"] == "text", out
    if out["max_box_pct"] >= 2:
        assert not any(m.startswith("rec-") for m in out["models"]), out


def test_small_title_is_read(url):
    # Below the 2 % box rule, so the reading models run. In the image this
    # runs as the non-root user without network: nothing may be downloaded.
    status, out = post(url, body(poster("FAIRY TAIL", size=18)))
    assert status == 200, out
    assert any(m.startswith("rec-") for m in out["models"]), out
    assert out["verdict"] == "text" and out["title_match"] >= 90, out
