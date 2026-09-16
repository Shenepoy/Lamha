#!/usr/bin/env bash
# Install a conda-forge GTK4 prefix so the AppImage can bundle modern GTK
# while the binary still links against an old glibc (Ubuntu 22.04 / 2.35).
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PREFIX="${LAMHA_GTK_PREFIX:-$ROOT_DIR/.ci-gtk}"
SPEC="$ROOT_DIR/scripts/ci/portable_gtk.txt"
MAMBA_BIN="${LAMHA_MICROMAMBA:-$HOME/.local/bin/micromamba}"

export_var() {
  local name="$1"
  local value="$2"
  export "${name}=${value}"
  if [[ -n "${GITHUB_ENV:-}" ]]; then
    echo "${name}=${value}" >> "$GITHUB_ENV"
  fi
}

if [[ ! -x "$MAMBA_BIN" ]]; then
  tmp="$(mktemp -d)"
  curl -fsSL https://micro.mamba.pm/api/micromamba/linux-64/latest | tar -xj -C "$tmp" bin/micromamba
  mkdir -p "$(dirname "$MAMBA_BIN")"
  mv "$tmp/bin/micromamba" "$MAMBA_BIN"
  rm -rf "$tmp"
fi

mapfile -t specs < <(grep -vE '^[[:space:]]*(#|$)' "$SPEC")
if [[ ! -f "$PREFIX/conda-meta/history" ]]; then
  "$MAMBA_BIN" create -y -p "$PREFIX" -c conda-forge "${specs[@]}"
else
  "$MAMBA_BIN" install -y -p "$PREFIX" -c conda-forge "${specs[@]}"
fi

# Keep the conda GTK metadata first, but retain the host PipeWire metadata.
# PipeWire is intentionally taken from the Ubuntu host so the AppImage can
# connect to the compositor's portal-provided remote at runtime.
multiarch="$(dpkg-architecture -qDEB_HOST_MULTIARCH 2>/dev/null || echo x86_64-linux-gnu)"
pc_path="$PREFIX/lib/pkgconfig:${PREFIX}/share/pkgconfig:/usr/lib/${multiarch}/pkgconfig:/usr/share/pkgconfig"
export_var LAMHA_GTK_PREFIX "$PREFIX"
export_var PKG_CONFIG_PATH "$pc_path"
export_var PKG_CONFIG_LIBDIR "$pc_path"
export_var LD_LIBRARY_PATH "$PREFIX/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
export_var LD_GTK_LIBRARY_PATH "$PREFIX/lib"
export_var GI_TYPELIB_PATH "$PREFIX/lib/girepository-1.0"
export_var XDG_DATA_DIRS "$PREFIX/share${XDG_DATA_DIRS:+:$XDG_DATA_DIRS}"
export_var PATH "$PREFIX/bin:$PATH"

pc="$PREFIX/bin/pkg-config"
if [[ ! -x "$pc" ]]; then
  pc="$PREFIX/bin/pkgconf"
fi

# gtk4.pc Requires.private many modules whose conda runtime packages omit .pc files.
pc_mods=(gtk4 glib-2.0 gobject-introspection-1.0)
for _ in $(seq 1 25); do
  if "$pc" --exists "${pc_mods[@]}" 2>/dev/null; then
    break
  fi
  err="$("$pc" --exists --print-errors "${pc_mods[@]}" 2>&1 || true)"
  echo "$err"
  missing="$(printf '%s\n' "$err" | sed -n "s/.*Package '\\([^']*\\)', required by.*/\\1/p" | head -n 1)"
  if [[ -z "$missing" ]]; then
    echo "conda GTK prefix is missing required pkg-config modules" >&2
    exit 1
  fi
  echo "installing pkg-config module $missing"
  if ! "$MAMBA_BIN" install -y -p "$PREFIX" -c conda-forge "$missing"; then
    "$MAMBA_BIN" install -y -p "$PREFIX" -c conda-forge "lib${missing}"
  fi
done
if ! "$pc" --exists --print-errors "${pc_mods[@]}"; then
  echo "conda GTK prefix is missing required pkg-config modules" >&2
  exit 1
fi

echo "gtk4 $($pc --modversion gtk4) glib $($pc --modversion glib-2.0) prefix=$PREFIX"
