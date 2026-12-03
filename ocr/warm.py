"""Run at image build: instantiate the detector and every reading model once so
RapidOCR downloads them into the image (no downloads at runtime).

Each reading model also reads one blank image: RapidOCR's reader loads a font
for its result drawing on the first read and downloads it when missing. At
runtime the service runs as a non-root user (the package folder is read-only)
and may be offline, so the fonts have to be fetched here."""
import numpy as np

import check
from engine import _rapid

_rapid()
blank = np.full((32, 96, 3), 255, dtype=np.uint8)
for name in check.MODEL_LANGS:
    reader = _rapid(name)
    reader(blank, use_det=False, use_cls=False, use_rec=True)
    print("baked", name)
