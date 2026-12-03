FROM python:3.11-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends libglib2.0-0 libgl1 curl \
    && apt-get clean && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY check.py engine.py server.py warm.py ./
# Bake the detector and all reading models into the image: works offline.
RUN python warm.py

RUN useradd -r -u 10001 ocr && mkdir /models && chown ocr /models
# Starts as root only to fix the ownership of /models (bind mounts are created
# root-owned), then runs the service as the ocr user.
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
VOLUME /models
EXPOSE 8000
HEALTHCHECK --interval=10s --timeout=3s --retries=12 CMD curl -sf http://localhost:8000/health || exit 1
ENTRYPOINT ["/entrypoint.sh"]
CMD ["python", "server.py"]
