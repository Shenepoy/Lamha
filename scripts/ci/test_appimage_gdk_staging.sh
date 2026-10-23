#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fixture="$(mktemp -d)"
trap 'rm -rf "$fixture"' EXIT
source_directory="$fixture/prefix/lib/gdk-pixbuf-2.0/2.10.0"
compat_directory="$fixture/compat"
mkdir -p "$source_directory/loaders" "$compat_directory"
printf 'loader fixture\n' > "$source_directory/loaders/loader.so"
ln -s "$fixture/prefix/lib/gdk-pixbuf-2.0" "$compat_directory/gdk-pixbuf-2.0"

for attempt in 1 2; do
  bash "$root/packaging/appimage/stage_gdk_pixbuf.sh" "$source_directory" "$compat_directory"
  test ! -L "$compat_directory/gdk-pixbuf-2.0"
  cmp "$source_directory/loaders/loader.so" "$compat_directory/gdk-pixbuf-2.0/2.10.0/loaders/loader.so"
done
printf 'staged only\n' > "$compat_directory/gdk-pixbuf-2.0/2.10.0/loaders/loader.so"
test "$(cat "$source_directory/loaders/loader.so")" = 'loader fixture'
echo 'AppImage GdkPixbuf staging regression test passed'
