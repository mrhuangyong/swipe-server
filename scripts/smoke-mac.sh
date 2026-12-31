#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/bin/dir-serve"
FIXTURE="$(mktemp -d /tmp/swipe-smoke.XXXXXX)"
OUT="$(mktemp -d /tmp/swipe-visual.XXXXXX)"
PORT=""
ENABLED_PORT=""
cleanup() { if [ -n "$PORT" ]; then "$BIN" stop "$PORT" >/dev/null 2>&1 || true; fi; if [ -n "$ENABLED_PORT" ]; then "$BIN" stop "$ENABLED_PORT" >/dev/null 2>&1 || true; fi; rm -rf "$FIXTURE"; }
trap cleanup EXIT
python3 "$ROOT/scripts/make-fixture.py" "$FIXTURE"
START="$("$BIN" -d --host 127.0.0.1 "$FIXTURE")"
echo "$START"
PORT="$(echo "$START"|awk '/^端口: /{print $2}')"
test -n "$PORT"
export SWIPE_TEST_URL="http://127.0.0.1:$PORT/"
export SWIPE_TEST_OUTPUT="$OUT"
ENABLED="$("$BIN" -d --host 127.0.0.1 --download -t "我的素材库" "$FIXTURE")"
ENABLED_PORT="$(echo "$ENABLED"|awk '/^端口: /{print $2}')"
export SWIPE_TEST_ENABLED_URL="http://127.0.0.1:$ENABLED_PORT/"
curl -fsS -H 'Range: bytes=0-99' "${SWIPE_TEST_URL}file/1.mp4" >/dev/null
[ "$(curl -sS -o /dev/null -w '%{http_code}' "${SWIPE_TEST_URL}file/.secret")" = 403 ]
[ "$(curl -sS -o /dev/null -w '%{http_code}' "${SWIPE_TEST_URL}file/hidden-link.txt")" = 403 ]
[ "$(curl -sS -o /dev/null -w '%{http_code}' -X PUT "${SWIPE_TEST_URL}file/1.mp4")" = 405 ]
(cd "$ROOT/web" && node test-options.mjs && node test-browser.mjs && node test-autoplay.mjs)
echo "Browser screenshots: $OUT"
