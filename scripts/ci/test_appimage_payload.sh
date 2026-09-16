#!/usr/bin/env bash
set -euo pipefail

appdir="${1:-}"
if [[ -z "$appdir" || ! -d "$appdir" ]]; then
  echo "usage: $0 <AppDir>" >&2
  exit 2
fi

payload="$appdir/usr/bin/lamha"
if [[ ! -x "$payload" ]]; then
  echo "AppImage payload is missing or not executable: $payload" >&2
  exit 1
fi

# linuxdeploy-plugin-gtk intentionally excludes several font/runtime libraries
# that Pango needs. Assert that the explicit copies are present in the AppDir,
# so the smoke test does not accidentally pass by borrowing the build host's
# libraries.
for soname in \
  libharfbuzz.so.0 \
  libfreetype.so.6 \
  libfribidi.so.0 \
  libfontconfig.so.1 \
  libwayland-client.so.0; do
  library="$appdir/usr/lib/$soname"
  if [[ ! -f "$library" ]]; then
    echo "AppImage is missing required bundled library: $library" >&2
    exit 1
  fi
done

# --version exercises the real ELF payload and its bundled GTK dependency
# graph without opening a window or requiring a desktop session. Keep the
# AppDir first in the search path to mirror AppRun's runtime environment.
version_output="$(
  APPDIR="$appdir" \
  LD_LIBRARY_PATH="$appdir/usr/lib:/run/current-system/sw/lib:/usr/lib:/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}" \
    "$payload" --version
)"

if [[ ! "$version_output" =~ ^lamha[[:space:]][0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "unexpected Lamha version output: $version_output" >&2
  exit 1
fi

printf '%s\n' "AppImage payload smoke test passed: $version_output"
