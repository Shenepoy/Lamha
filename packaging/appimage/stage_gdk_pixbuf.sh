#!/usr/bin/env bash
# Stage GdkPixbuf loaders in the writable GTK compatibility tree.
set -euo pipefail

source_directory="$1"
compat_directory="$2"
runtime_directory="$compat_directory/gdk-pixbuf-2.0"
target="$runtime_directory/2.10.0"
# GTK's library directory may expose this as a link into the runtime prefix.
# Replace only that link so staging never writes into or copies onto its source.
if [[ -L "$runtime_directory" ]]; then
  rm -f "$runtime_directory"
fi
mkdir -p "$target"
chmod -R u+w "$target"
cp -a "$source_directory"/. "$target/"
chmod -R u+w "$target"
