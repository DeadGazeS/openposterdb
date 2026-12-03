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


def test_truncated_image_is_refused_not_failed(url):
    # A cut-off file fails the same way every time: 422 (retry in a day), not 500.
    assert post(url, body(poster()[:2000]))[0] == 422


def test_null_titles_is_a_box_only_check(url):
    # Go sends null for a title without known names.
    status, out = post(url, {"image": base64.b64encode(poster()).decode(), "langs": None, "titles": None})
    assert status == 200 and out["verdict"] == "clean", out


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


def general(img, titles=("FAIRY TAIL",)):
    return {**body(img, titles), "profile": "general"}


def test_health_lists_profile_versions(url):
    with urllib.request.urlopen(url + "/health") as r:
        h = json.load(r)
    assert h["versions"] == {"anime": "3", "general": "g1"}, h


def test_unknown_profile_is_refused(url):
    assert post(url, {**body(poster()), "profile": "bogus"})[0] == 400


def test_general_clean_poster(url):
    status, out = post(url, general(poster()))
    assert status == 200 and out["verdict"] == "clean" and out["profile"] == "general", out
    assert out["version"] == "g1"
    assert "det-v5-mobile@320" in out["models"], out


def test_general_big_title_is_read_before_it_counts(url):
    # Letters this big make a box >= 2 %: "text" only because they were read.
    status, out = post(url, general(poster("FAIRY TAIL", size=120)))
    assert status == 200 and out["verdict"] == "text", out
    assert out["confirmed"] or out["title_match"] >= 90, out


def test_general_box_without_letters_is_not_text(url):
    # A big bright shape: the detector may box it, but nothing in it reads as letters.
    img = Image.new("RGB", (600, 900), (30, 40, 90))
    d = ImageDraw.Draw(img)
    for i in range(12):
        d.ellipse([100 + i * 10, 200 + i * 10, 500 - i * 10, 600 - i * 10], outline=(250, 250, 250), width=3)
    buf = io.BytesIO()
    img.save(buf, "PNG")
    status, out = post(url, general(buf.getvalue(), titles=()))
    assert status == 200 and out["verdict"] != "text", out


def test_general_small_title_is_read(url):
    status, out = post(url, general(poster("FAIRY TAIL", size=18)))
    assert status == 200 and out["verdict"] == "text" and out["title_match"] >= 90, out


def test_busy_answers_503_before_reading_the_body(url, monkeypatch):
    # Every slot taken: the next request is refused at once, so concurrent
    # requests can't each hold a body and a decoded image in memory.
    full = threading.BoundedSemaphore(1)
    full.acquire()
    monkeypatch.setattr(server, "SLOTS", full)
    status, resp = post(url, body(poster()))
    assert status == 503 and resp.get("busy") is True


def test_handler_has_a_socket_timeout():
    # Without one, a client that sends Content-Length and then nothing holds a slot forever.
    assert server.Handler.timeout == 15


def test_stalled_client_frees_its_slot(url, monkeypatch):
    import socket
    import time

    monkeypatch.setattr(server.Handler, "timeout", 0.5)
    monkeypatch.setattr(server, "SLOTS", threading.BoundedSemaphore(1))
    host, port = url.removeprefix("http://").split(":")
    stalled = socket.create_connection((host, int(port)))
    try:
        stalled.sendall(b"POST /check HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\n"
                        b"Content-Length: 100000\r\n\r\n")
        time.sleep(1.5)  # the read times out after 0.5 s and the slot is released
        status, out = post(url, body(poster()))
        assert status == 200 and out["verdict"] == "clean", out
    finally:
        stalled.close()


def test_failed_requests_free_their_slots(url, monkeypatch):
    import engine as engine_mod
    import http.client

    monkeypatch.setattr(server, "SLOTS", threading.BoundedSemaphore(2))
    host, port = url.removeprefix("http://").split(":")

    def raw(headers, payload=b""):
        c = http.client.HTTPConnection(host, int(port), timeout=10)
        c.putrequest("POST", "/check")
        for k, v in headers.items():
            c.putheader(k, v)
        c.endheaders()
        if payload:
            c.send(payload)
        status = c.getresponse().status
        c.close()
        return status

    for _ in range(3):
        assert post(url, {"image": "!!!"})[0] == 400
        assert raw({"Content-Length": "5"}, b"{bad}") == 400
        assert raw({"Content-Length": str(server.MAX_BODY + 1)}) == 413
        assert post(url, body(b"not an image"))[0] == 422
        assert post(url, body(poster()[:2000]))[0] == 422
    with monkeypatch.context() as m:
        m.setattr(engine_mod, "MAX_SECONDS", 0.0)
        for _ in range(3):
            assert post(url, body(poster("FAIRY TAIL", size=14)))[0] == 503
    with monkeypatch.context() as m:
        m.setattr(server.engine, "check", lambda *a, **k: (_ for _ in ()).throw(RuntimeError("boom")))
        for _ in range(3):
            assert post(url, body(poster()))[0] == 500
    status, out = post(url, body(poster()))
    assert status == 200 and out["verdict"] == "clean", out


def test_reading_models_preloaded():
    # Loading a reader inside a check would count against its time cap.
    import check
    import engine as engine_mod

    e = Engine()
    assert {"ch", "latin"} <= set(e.loaded)
    # warm.py bakes every model of check.MODEL_LANGS: the preloaded ones are among them.
    assert set(engine_mod.PRELOAD_READERS) <= set(check.MODEL_LANGS)
