#!/usr/bin/env bash
# Rebuild magpie from this repo and install it into /Applications.
#
# The order matters, and each step exists for a reason:
#
#   1. build the bundle (make app)
#   2. sign it adhoc with the Apple Events entitlement — the bundle the
#      Makefile makes has no bundle signature, and an unsigned bundle at
#      /Applications is what macOS 26's Launch Constraint refuses to run
#      (the app is killed with SIGKILL: Code Signature Invalid)
#   3. smoke-test the binary on a spare port BEFORE replacing anything
#   4. quit the running app, so nothing holds the old binary
#   5. swap the bundle the way the repo's own updater does: the new one
#      beside the old, then the old aside, then the new in place — a
#      half-finished move leaves the app gone
#   6. relaunch and check the gateway answers
#
# Usage: ./rebuild-and-install.sh [--no-sign] [--keep-old]

set -euo pipefail

# This script lives in <repo>/scripts/provision/, so the repo is two levels up.
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
APP_SRC="$REPO/magpie.app"
APP_DST="/Applications/magpie.app"
ENTITLEMENTS="$REPO/build/darwin/magpie.entitlements"
SIGN=1
KEEP_OLD=0

for arg in "$@"; do
  case "$arg" in
    --no-sign) SIGN=0 ;;
    --keep-old) KEEP_OLD=1 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

say() { printf '\n== %s\n' "$*"; }

say "build the bundle"
cd "$REPO"
make app

if [ "$SIGN" -eq 1 ]; then
  say "sign the bundle (adhoc, with the Apple Events entitlement)"
  codesign --force --sign - \
    --entitlements "$ENTITLEMENTS" \
    --timestamp=none \
    "$APP_SRC"
  codesign --verify --deep --strict "$APP_SRC"
  echo "signed and verified"
else
  say "skipping the signature (--no-sign)"
fi

say "smoke-test the new binary on a spare port"
SMOKE_DIR="$(mktemp -d)"
XDG_CONFIG_HOME="$SMOKE_DIR/config" XDG_CACHE_HOME="$SMOKE_DIR/cache" \
  MAGPIE_ADDR=127.0.0.1:3499 "$APP_SRC/Contents/MacOS/magpie" serve \
  > "$SMOKE_DIR/log" 2>&1 &
SMOKE_PID=$!
cleanup() {
  kill "$SMOKE_PID" 2>/dev/null || true
  wait "$SMOKE_PID" 2>/dev/null || true
  rm -rf "$SMOKE_DIR"
}
trap cleanup EXIT

for _ in $(seq 1 30); do
  if curl -fsS -m 3 -o /dev/null http://127.0.0.1:3499/ 2>/dev/null; then break; fi
  if ! kill -0 "$SMOKE_PID" 2>/dev/null; then
    echo "the new binary died on startup:" >&2
    cat "$SMOKE_DIR/log" >&2
    exit 1
  fi
  sleep 1
done
curl -fsS -m 5 -o /dev/null http://127.0.0.1:3499/ || {
  echo "the new binary did not answer on :3499" >&2
  cat "$SMOKE_DIR/log" >&2
  exit 1
}
echo "the new binary serves on :3499"
cleanup
trap - EXIT

say "quit the running magpie (it holds the old binary)"
osascript -e 'tell application id "com.yetone.magpie" to quit' 2>/dev/null || true
sleep 3
if pgrep -f "$APP_DST/Contents/MacOS/magpie" >/dev/null; then
  pkill -f "$APP_DST/Contents/MacOS/magpie" || true
  sleep 3
fi
pgrep -f "$APP_DST/Contents/MacOS/magpie" >/dev/null && {
  echo "magpie would not quit" >&2; exit 1; }

say "swap the bundle in"
rm -rf "/Applications/.magpie.app.new"
cp -a "$APP_SRC" "/Applications/.magpie.app.new"
rm -rf "$APP_DST.old"
mv "$APP_DST" "$APP_DST.old"
mv "/Applications/.magpie.app.new" "$APP_DST"
if [ "$KEEP_OLD" -eq 0 ]; then
  rm -rf "$APP_DST.old"
else
  echo "the old bundle is kept at $APP_DST.old"
fi

say "relaunch and check"
open -a "$APP_DST"
for _ in $(seq 1 40); do
  if curl -fsS -m 3 -o /dev/null http://127.0.0.1:3425/ 2>/dev/null; then break; fi
  sleep 1
done
if ! curl -fsS -m 5 -o /dev/null http://127.0.0.1:3425/; then
  echo "the gateway did not come up after the swap:" >&2
  tail -30 "$HOME/Library/Logs/magpie/app.log" >&2 || true
  echo "the old bundle is at $APP_DST.old" >&2
  exit 1
fi

echo
echo "installed: $("$APP_DST/Contents/MacOS/magpie" --version 2>/dev/null | tail -1)"
echo "gateway:   http://127.0.0.1:3425"
