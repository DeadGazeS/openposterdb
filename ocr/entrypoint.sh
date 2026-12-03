#!/bin/sh
set -e

# Make the models directory writable by the ocr user. A bind mount that does
# not exist yet is created by Docker as root, and the image's own chown does
# not apply to a bind mount, so the AnimeText download would fail with
# "Permission denied". Ownership is only fixed when something near the top is
# wrong, so a populated directory is not re-chowned on every start.
setup_models_dir() {
    dir="${OCR_MODELS_DIR:-/models}"
    mkdir -p "$dir"
    if [ -n "$(find "$dir" -maxdepth 2 ! -user ocr -print -quit 2>/dev/null)" ]; then
        chown -R ocr:ocr "$dir" || echo "entrypoint: warning: could not change the owner of $dir; the AnimeText download may fail" >&2
    fi
}

# Started with --user / runAsNonRoot: nothing to set up or drop.
if [ "$(id -u)" != "0" ]; then
    exec "$@"
fi
setup_models_dir
# setpriv execs the server directly, so it stays PID 1 and gets SIGTERM itself.
exec setpriv --reuid=ocr --regid=ocr --init-groups -- "$@"
