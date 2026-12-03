"""The models: PP-OCRv5 mobile detector and readers (RapidOCR, ONNX Runtime),
and the optional AnimeText YOLO12-s detector."""
import hashlib
import io
import logging
import os
import threading
import time
import urllib.request

import numpy as np
from PIL import Image, UnidentifiedImageError

import check

log = logging.getLogger("ocr")

MAX_SIDE = 1280
# Second, coarser detection pass, run only when the poster could still be
# "clean" (title logo): it finds stylized titles the fine pass misses.
CLEAN_SIDE = 640
MAX_BOXES = 40
# "general" profile: detection at these long sides besides MAX_SIDE. Real sizes:
# the small-size detector never scales an image up (see _rapid(small=True)).
GENERAL_SIDES = (640, 320)
# "general": how many of the largest boxes (all passes, overlaps merged) are read.
GENERAL_READ = 20
ANIMETEXT_CONF = 0.2
# Reading models loaded at start (check.MODEL_LANGS keys): ch covers zh/ja/en,
# latin the other Western languages, so almost every check uses one of them.
PRELOAD_READERS = ("ch", "latin")
# Time budget per check, waiting for the lock included (OCR_MAX_SECONDS). It
# stays below the app's 10 s request timeout, so the service gives up before the
# app does instead of working on for a client that has left.
MAX_SECONDS = float(os.environ.get("OCR_MAX_SECONDS", "8"))


# Posters are a few megapixels. Pillow refuses an image above twice this
# (DecompressionBombError -> 422); its default (~179 MP) would let one poster
# take over a gigabyte here, with up to three full-size copies held.
Image.MAX_IMAGE_PIXELS = 20_000_000


class TimeCap(Exception):
    """The check ran out of its time budget (the CPU is too slow for it)."""


class BadImage(Exception):
    """The bytes are not a usable image (cut off, corrupt): the same bytes fail again."""
ANIMETEXT_SHA256 = "836da98a0fb1bc5f9b3ce38812cebe59e9bf11bfbeb22aefdc01ea10060a36b1"
ANIMETEXT_URL = "https://huggingface.co/deepghs/AnimeText_yolo/resolve/main/yolo12s_animetext/model.onnx"
ANIMETEXT_FILE = "yolo12s_animetext.onnx"


def _rapid(rec_lang=None, small=False):
    from rapidocr import LangRec, ModelType, OCRVersion, RapidOCR

    params = {
        "Det.ocr_version": OCRVersion.PPOCRV5,
        "Det.model_type": ModelType.MOBILE,
        "Global.text_score": 0.0,
        "Global.use_cls": False,
    }
    if small:
        # RapidOCR scales any image up until its short side is Det.limit_side_len
        # (736): a 640 px copy is detected at ~1080 px. A tiny limit keeps the size
        # the caller chose, so letters too big for the detector at 1280 px are found.
        params.update({"Det.limit_side_len": 32, "Global.min_side_len": 1})
    if rec_lang:
        params.update({"Rec.ocr_version": OCRVersion.PPOCRV5, "Rec.model_type": ModelType.MOBILE,
                       "Rec.lang_type": getattr(LangRec, rec_lang.upper())})
    return RapidOCR(params=params)


def _sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def fetch_animetext(directory):
    """The AnimeText model file in directory, downloaded once. Every copy, a
    downloaded one or one placed there by hand (the Hugging Face repo is gated:
    set HF_TOKEN, or drop the file in), must match the pinned SHA-256. A
    download that doesn't is discarded, so the next start tries again."""
    path = os.path.join(directory, ANIMETEXT_FILE)
    if not os.path.exists(path):
        os.makedirs(directory, exist_ok=True)
        req = urllib.request.Request(os.environ.get("OCR_ANIMETEXT_URL", ANIMETEXT_URL))
        if os.environ.get("HF_TOKEN"):
            # Unredirected: the token must not follow a redirect to the CDN
            # (or wherever OCR_ANIMETEXT_URL leads).
            req.add_unredirected_header("Authorization", "Bearer " + os.environ["HF_TOKEN"])
        log.warning("OCR_ANIMETEXT_ENABLED: downloading the AnimeText model. Its weights are GPL-3.0 and "
                    "its training data CC-BY-NC-SA (non-commercial use only).")
        tmp = path + ".part"
        try:
            with urllib.request.urlopen(req, timeout=120) as r, open(tmp, "wb") as f:
                while chunk := r.read(1 << 20):
                    f.write(chunk)
            if _sha256(tmp) != ANIMETEXT_SHA256:
                raise RuntimeError("downloaded AnimeText model does not match the pinned SHA-256")
            os.replace(tmp, path)
        finally:
            if os.path.exists(tmp):
                os.remove(tmp)
    if _sha256(path) != ANIMETEXT_SHA256:
        raise RuntimeError("AnimeText model %s does not match the pinned SHA-256" % path)
    return path


class Engine:
    def __init__(self, animetext_dir=None):
        self._lock = threading.Lock()  # one check at a time: the sessions are shared
        self._det = _rapid()
        # Loaded here, not by the first "general" check: that load would count
        # against the check's time cap (OCR_MAX_SECONDS) on a slow CPU.
        self._det_small = _rapid(small=True)
        # The common reading models too, for the same reason; others still load
        # on first use. warm.py bakes every reading model into the image.
        self._readers = {name: _rapid(name) for name in PRELOAD_READERS}
        self._yolo = None
        self.animetext = False
        if animetext_dir:
            try:
                import onnxruntime as ort

                opts = ort.SessionOptions()
                opts.intra_op_num_threads = int(os.environ.get("OCR_THREADS", "4"))
                self._yolo = ort.InferenceSession(fetch_animetext(animetext_dir), opts, providers=["CPUExecutionProvider"])
                self.animetext = True
            except Exception as e:  # keep serving with the PaddleOCR detector alone
                log.error("AnimeText unavailable, continuing without it: %s", e)

    @property
    def loaded(self):
        return sorted(self._readers)

    def reader(self, name):
        if name not in self._readers:
            self._readers[name] = _rapid(name)
        return self._readers[name]

    def _paddle_boxes(self, arr, det=None):
        out = (det or self._det)(arr, use_det=True, use_cls=False, use_rec=False)
        boxes = []
        if out.boxes is not None:
            for pts in out.boxes:
                xs, ys = [p[0] for p in pts], [p[1] for p in pts]
                boxes.append((min(xs), min(ys), max(xs), max(ys)))
        return boxes

    def _yolo_boxes(self, img):
        sess = self._yolo
        inp = sess.get_inputs()[0]
        size = inp.shape[2] if isinstance(inp.shape[2], int) else 640
        w, h = img.size
        s = size / max(w, h)
        nw, nh = round(w * s), round(h * s)
        px, py = (size - nw) // 2, (size - nh) // 2
        canvas = Image.new("RGB", (size, size), (114, 114, 114))
        canvas.paste(img.resize((nw, nh), Image.BILINEAR), (px, py))
        x = np.asarray(canvas, dtype=np.float32).transpose(2, 0, 1)[None] / 255.0
        pred = sess.run(None, {inp.name: x})[0][0]  # (5, N): cx, cy, w, h, conf
        if pred.shape[0] > pred.shape[1]:
            pred = pred.T
        cand = [(cx, cy, bw, bh, c) for cx, cy, bw, bh, c in pred.T if c >= ANIMETEXT_CONF]
        cand.sort(key=lambda b: -b[4])
        boxes = []
        for cx, cy, bw, bh, _ in cand:
            b = ((cx - bw / 2 - px) / s, (cy - bh / 2 - py) / s, (cx + bw / 2 - px) / s, (cy + bh / 2 - py) / s)
            if all(_iou(b, k) < 0.5 for k in boxes):
                boxes.append(b)
            if len(boxes) >= MAX_BOXES:
                break
        return boxes

    def check(self, data, langs, titles, max_seconds=None, profile="anime"):
        t0 = time.time()
        deadline = t0 + (MAX_SECONDS if max_seconds is None else max_seconds)

        def over():
            return time.time() > deadline

        try:
            img = Image.open(io.BytesIO(data)).convert("RGB")
        except (UnidentifiedImageError, Image.DecompressionBombError):
            raise
        except (OSError, SyntaxError, ValueError) as e:
            # A cut-off or corrupt file ("image file is truncated").
            raise BadImage(str(e)) from e
        w, h = img.size
        small = img.copy()
        small.thumbnail((MAX_SIDE, MAX_SIDE))
        sx = w / small.size[0]
        arr = np.asarray(small)[:, :, ::-1]
        if not self._lock.acquire(timeout=max(0.0, deadline - time.time())):
            raise TimeCap("waited too long for the previous check")
        try:
            # The wait may have used up the budget: don't start detection then.
            if over():
                raise TimeCap("waited %.1f s for the previous check" % (time.time() - t0))
            if profile == "general":
                res = self._general(img, arr, sx, langs, titles, over, deadline - t0)
                res["ms"] = int((time.time() - t0) * 1000)
                return res
            boxes = [tuple(v * sx for v in b) for b in self._paddle_boxes(arr)]
            models = ["det-v5-mobile"]
            if self._yolo is not None:
                boxes += self._yolo_boxes(img)
                models.append("animetext-s")
            boxes = [(max(0, a), max(0, b), min(w, c), min(h, d)) for a, b, c, d in boxes]
            area = max([(c - a) * (d - b) / (w * h) * 100 for a, b, c, d in boxes], default=0.0)

            texts = []
            match = 0.0
            # A box this large is "text" whatever is read: nothing to read.
            read = titles and boxes and area < check.TEXT_BOX_PCT
            if read:
                big = sorted(boxes, key=lambda b: -(b[2] - b[0]) * (b[3] - b[1]))[:MAX_BOXES]
                crops = [np.asarray(img.crop(tuple(int(v) for v in b)))[:, :, ::-1] for b in big
                         if b[2] - b[0] >= 4 and b[3] - b[1] >= 4]
                for name in check.models_for(langs):
                    rd = self.reader(name)
                    models.append("rec-" + name)
                    for crop in crops:
                        if over():
                            raise TimeCap("reading took longer than %.0f s" % (deadline - t0))
                        out = rd(crop, use_det=False, use_cls=False, use_rec=True)
                        if out.txts:
                            texts += [t for t, s in zip(out.txts, out.scores) if s >= check.MIN_READ_SCORE]
                    match = check.title_match(titles, texts)
                    if match >= check.TITLE_MATCH:
                        break  # already "text": the other reading models can't change that
            # Only a poster that could still be "clean" needs the 640 px pass.
            area640 = 0.0
            if area <= check.CLEAN_BOX_PCT and match < check.PARTIAL_MATCH:
                if over():
                    raise TimeCap("the 640 px pass started after %.0f s" % (deadline - t0))
                coarse = img.copy()
                coarse.thumbnail((CLEAN_SIDE, CLEAN_SIDE))
                s640 = w / coarse.size[0]
                boxes640 = [tuple(v * s640 for v in b) for b in self._paddle_boxes(np.asarray(coarse)[:, :, ::-1])]
                area640 = max([(c - a) * (d - b) / (w * h) * 100 for a, b, c, d in boxes640], default=0.0)
                models.append("det-v5-mobile@640")
        finally:
            self._lock.release()
        return {
            "verdict": check.decide(area, match, area640),
            "max_box_pct": round(area, 2),
            "max_box_pct_640": round(area640, 2),
            "title_match": round(match),
            "models": models,
            "version": check.CHECK_VERSION,
            "profile": "anime",
            "ms": int((time.time() - t0) * 1000),
        }

    def _general(self, img, arr, sx, langs, titles, over, budget):
        """The "general" profile (check.decide_general); the caller holds the lock."""
        w, h = img.size
        pct = lambda b: (b[2] - b[0]) * (b[3] - b[1]) / (w * h) * 100
        boxes = [tuple(v * sx for v in b) for b in self._paddle_boxes(arr)]
        models = ["det-v5-mobile"]
        if self._yolo is not None:
            boxes += self._yolo_boxes(img)
            models.append("animetext-s")
        area_small = 0.0
        for side in GENERAL_SIDES:
            if over():
                raise TimeCap("the %d px pass started after %.0f s" % (side, budget))
            sm = img.copy()
            sm.thumbnail((side, side))
            k = w / sm.size[0]
            found = [tuple(v * k for v in b) for b in self._paddle_boxes(np.asarray(sm)[:, :, ::-1], self._det_small)]
            boxes += found
            models.append("det-v5-mobile@%d" % side)
            if side == GENERAL_SIDES[0]:
                area_small = max(map(pct, [_clip(b, w, h) for b in found]), default=0.0)
        boxes = [_clip(b, w, h) for b in boxes]
        area = max(map(pct, boxes), default=0.0)

        # Read the largest boxes; the same text found at several sizes is read once.
        uniq = []
        for b in sorted(boxes, key=lambda b: -pct(b)):
            if b[2] - b[0] >= 4 and b[3] - b[1] >= 4 and all(_iou(b, u) < 0.7 for u in uniq):
                uniq.append(b)
            if len(uniq) >= GENERAL_READ:
                break
        crops = [(pct(b), np.asarray(img.crop(tuple(int(v) for v in b)))[:, :, ::-1]) for b in uniq]
        texts, match, confirmed = [], 0.0, False
        for name in check.models_for(langs):
            rd = self.reader(name)
            models.append("rec-" + name)
            for size, crop in crops:
                if over():
                    raise TimeCap("reading took longer than %.0f s" % budget)
                out = rd(crop, use_det=False, use_cls=False, use_rec=True)
                for t, s in zip(out.txts or [], out.scores or []):
                    if s >= check.MIN_READ_SCORE:
                        texts.append(t)
                    if size >= check.TEXT_BOX_PCT and check.readable(t, s):
                        confirmed = True
            if titles:
                match = check.title_match(titles, texts)
            if confirmed or match >= check.TITLE_MATCH:
                break  # already "text": the other reading models can't change that
        return {
            "verdict": check.decide_general(area, match, confirmed),
            "max_box_pct": round(area, 2),
            "max_box_pct_640": round(area_small, 2),
            "title_match": round(match),
            "confirmed": confirmed,
            "models": models,
            "version": check.GENERAL_VERSION,
            "profile": "general",
        }


def _clip(b, w, h):
    return (max(0, b[0]), max(0, b[1]), min(w, b[2]), min(h, b[3]))


def _iou(a, b):
    ix = max(0.0, min(a[2], b[2]) - max(a[0], b[0]))
    iy = max(0.0, min(a[3], b[3]) - max(a[1], b[1]))
    inter = ix * iy
    union = (a[2] - a[0]) * (a[3] - a[1]) + (b[2] - b[0]) * (b[3] - b[1]) - inter
    return inter / union if union > 0 else 0.0
