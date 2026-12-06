#!/usr/bin/env bash
# Exercise GTK and real-pointer regressions without using the desktop session.
set -euo pipefail

scratch="$(mktemp -d)"
Xvfb -displayfd 3 -screen 0 1920x1080x24 -nolisten tcp \
  3>"$scratch/display" >"$scratch/xvfb.log" 2>&1 &
xvfb_pid=$!
trap 'kill "$xvfb_pid" 2>/dev/null || true; rm -rf "$scratch"' EXIT
for ((attempt=0; attempt<100; attempt++)); do
  [[ -s "$scratch/display" ]] && break
  sleep 0.05
done
if [[ ! -s "$scratch/display" ]]; then
  cat "$scratch/xvfb.log" >&2
  exit 1
fi

export DISPLAY=":$(cat "$scratch/display")"
export GDK_BACKEND=x11
export GSK_RENDERER=cairo
export GTK_A11Y=none
export GIO_USE_VFS=local
export XDG_CONFIG_HOME="$scratch/config"
export XDG_DATA_HOME="$scratch/data"
export LAMHA_TEST_TEXT=1
export LAMHA_TEST_TEXT_POINTER=1
export LAMHA_TEST_STROKE=1
export LAMHA_TEST_TYPOGRAPHY=1
export LAMHA_TEST_IMAGE_PREVIEWS=1
export LAMHA_TEST_CAPTURE_PORTAL=1
dbus-run-session -- go test ./internal/ui -count=1 -timeout=120s "$@"
