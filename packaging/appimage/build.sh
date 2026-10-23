#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
dist="$root/dist"
appdir="$dist/Lamha.AppDir"
arch="$(uname -m)"

case "$arch" in
  x86_64|aarch64) ;;
  *)
    echo "AppImage packaging is only scripted for x86_64 and aarch64, not $arch." >&2
    exit 1
    ;;
esac

if ! command -v go >/dev/null; then
  echo "Go is required to build Lamha." >&2
  exit 1
fi
if ! command -v pkg-config >/dev/null || ! pkg-config --exists gtk4; then
  echo "GTK4 development files and pkg-config are required (pkg-config gtk4)." >&2
  exit 1
fi
if ! pkg-config --exists libpipewire-0.3; then
  echo "PipeWire development files are required (pkg-config libpipewire-0.3)." >&2
  exit 1
fi
if ! command -v curl >/dev/null; then
  echo "curl is required to download linuxdeploy." >&2
  exit 1
fi

version="${LAMHA_VERSION:-}"
if [[ -z "$version" ]]; then
  version="$(tr -d '[:space:]' < "$root/VERSION")"
fi
if [[ ! "$version" =~ ^[0-9]{2}\.[0-9]{2}\.[0-9]+$ ]]; then
  echo "VERSION must be YY.0M.MICRO, got: ${version:-<empty>}" >&2
  exit 1
fi

# libspa's pkg-config metadata includes these harmless compiler flags. Go's
# cgo allow-list rejects them unless the build explicitly permits them.
export CGO_CFLAGS_ALLOW="${CGO_CFLAGS_ALLOW:--fno-strict-overflow|-fno-strict-aliasing}"

ldflags="-s -w -X github.com/lamha-app/lamha/internal/version.Version=${version}"

mkdir -p "$root/bin" "$dist"
(
  cd "$root"
  go build -trimpath -ldflags "$ldflags" -o "$root/bin/lamha" ./cmd/lamha
)

# linuxdeploy-plugin-gtk preserves read-only modes from Nix store files. Make
# the previous staging tree removable before starting a fresh bundle.
if [[ -d "$appdir" ]]; then
  chmod -R u+w "$appdir" 2>/dev/null || true
fi
rm -rf "$appdir"
mkdir -p \
  "$appdir/usr/bin" \
  "$appdir/usr/share/applications" \
  "$appdir/usr/share/icons/hicolor/scalable/apps" \
  "$appdir/usr/share/metainfo"

stamp_desktop() {
  local dest="$1"
  cp "$root/data/io.github.lamha.Lamha.desktop" "$dest"
  sed -i "s/Lamha-\*x86_64/Lamha-*${arch}/g" "$dest"
  if ! grep -q '^X-AppImage-Version=' "$dest"; then
    printf '\nX-AppImage-Version=%s\n' "$version" >> "$dest"
  fi
}

cp "$root/bin/lamha" "$appdir/usr/bin/lamha"
mkdir -p "$appdir/usr/share/licenses/lamha-fonts"
cp "$root/internal/typography/fonts/OFL.txt" "$root/internal/typography/fonts/SOURCE" \
  "$appdir/usr/share/licenses/lamha-fonts/"
is_elf() {
  [[ -f "$1" ]] || return 1
  [[ "$(od -An -tx1 -N4 "$1" 2>/dev/null | tr -d '[:space:]')" == "7f454c46" ]]
}

wl_copy_source=""
if command -v wl-copy >/dev/null 2>&1; then
  wl_copy_source="$(command -v wl-copy)"
  # Nix often exposes wl-copy as a shell wrapper around the real binary.
  # linuxdeploy's --executable option only accepts ELF files, so resolve the
  # wrapped path before copying it into the AppDir.
  if ! is_elf "$wl_copy_source"; then
    wrapped="$(sed -n 's/.*exec -a "\$0" "\([^"]*\)".*/\1/p' "$wl_copy_source" | tail -n 1)"
    if [[ -n "$wrapped" ]] && is_elf "$wrapped"; then
      wl_copy_source="$wrapped"
    else
      echo "Skipping non-ELF wl-copy wrapper: $wl_copy_source"
      wl_copy_source=""
    fi
  fi
fi
if [[ -n "$wl_copy_source" ]]; then
  # Keep Wayland clipboard export self-contained. GTK's regular clipboard
  # path needs an input serial, while wl-copy's data-control protocol works
  # for captures started from global shortcuts and hidden windows.
  cp "$wl_copy_source" "$appdir/usr/bin/wl-copy"
  chmod 0755 "$appdir/usr/bin/wl-copy"
fi
stamp_desktop "$appdir/usr/share/applications/io.github.lamha.Lamha.desktop"
stamp_desktop "$appdir/io.github.lamha.Lamha.desktop"
cp "$root/data/io.github.lamha.Lamha.metainfo.xml" "$appdir/usr/share/metainfo/io.github.lamha.Lamha.metainfo.xml"
sed -i "s/Lamha-\*x86_64/Lamha-*${arch}/g" \
  "$appdir/usr/share/metainfo/io.github.lamha.Lamha.metainfo.xml"
cp "$root/data/icons/hicolor/scalable/apps/io.github.lamha.Lamha.svg" \
  "$appdir/usr/share/icons/hicolor/scalable/apps/io.github.lamha.Lamha.svg"
cp "$root/data/icons/hicolor/scalable/apps/io.github.lamha.Lamha.svg" \
  "$appdir/io.github.lamha.Lamha.svg"

linuxdeploy="$dist/linuxdeploy-${arch}.AppImage"
plugin="$dist/linuxdeploy-plugin-gtk.sh"
appimagetool="$dist/appimagetool-${arch}.AppImage"
linuxdeploy_url="https://github.com/linuxdeploy/linuxdeploy/releases/download/continuous/linuxdeploy-${arch}.AppImage"
plugin_url="https://raw.githubusercontent.com/linuxdeploy/linuxdeploy-plugin-gtk/master/linuxdeploy-plugin-gtk.sh"
appimagetool_url="https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-${arch}.AppImage"

if [[ ! -x "$linuxdeploy" ]]; then
  curl -fsSL -o "$linuxdeploy" "$linuxdeploy_url"
  chmod +x "$linuxdeploy"
fi
if [[ ! -x "$plugin" ]]; then
  curl -fsSL -o "$plugin" "$plugin_url"
  chmod +x "$plugin"
fi
# Nix and a few other distributions place debugger sidecars such as
# libgobject-2.0.so.*-gdb.py next to the real shared objects. The upstream
# GTK plugin's broad *.so* glob sends those text files to linuxdeploy, which
# aborts while parsing their ELF header. Filter the candidate list in the
# downloaded plugin without changing the host installation.
if ! grep -q 'Lamha: ignore non-ELF debug sidecars' "$plugin"; then
  sed -i '/^[[:space:]]*LIBRARIES+=( "--library=\$file" )$/i\
        # Lamha: ignore non-ELF debug sidecars (for example Nix *.gdb.py files).\
        if [[ "$(od -An -tx1 -N4 "$file" 2>/dev/null | tr -d "[:space:]")" != "7f454c46" ]]; then continue; fi' "$plugin"
fi
if [[ ! -x "$appimagetool" ]]; then
  curl -fsSL -o "$appimagetool" "$appimagetool_url"
  chmod +x "$appimagetool"
fi

export APPIMAGE_EXTRACT_AND_RUN=1
export DEPLOY_GTK_VERSION=4
export UPDATE_INFORMATION="gh-releases-zsync|Zyzto|Lamha|latest|Lamha-*${arch}.AppImage.zsync"
export LDAI_UPDATE_INFORMATION="$UPDATE_INFORMATION"
export PATH="$(dirname "$plugin"):$PATH"

# linuxdeploy-plugin-gtk copies $libdir/gtk-4.0. GTK 4.20+ may omit that tree.
gtk4_libdir="$(pkg-config --variable=libdir gtk4 2>/dev/null || true)"
if [[ -n "$gtk4_libdir" ]]; then
  gtk_library_path="$gtk4_libdir"
  if [[ ! -d "$gtk4_libdir/gtk-4.0" ]]; then
    # Newer GTK packages fold the media modules into libgtk-4 and no longer
    # ship this directory. Keep linuxdeploy-plugin-gtk's expected path in a
    # writable build-local directory instead of modifying /usr or /nix/store.
    gtk_compat_dir="$dist/gtk-compat"
    mkdir -p "$gtk_compat_dir/gtk-4.0"
    # A previous run may have left a read-only typelib directory here. Remove
    # that generated entry before the link-copy loop recreates it.
    stale_gi_dir="$gtk_compat_dir/girepository-1.0"
    if [[ -e "$stale_gi_dir" || -L "$stale_gi_dir" ]]; then
      chmod -R u+w "$stale_gi_dir" 2>/dev/null || true
      rm -rf "$stale_gi_dir"
    fi
    for gtk_entry in "$gtk4_libdir"/*; do
      [[ -e "$gtk_entry" || -L "$gtk_entry" ]] || continue
      # Loaders are copied below. Linking this directory would make the copy
      # point back at its source, or create a nested link on repeated builds.
      [[ "$(basename "$gtk_entry")" == gdk-pixbuf-2.0 ]] && continue
      ln -sfn "$gtk_entry" "$gtk_compat_dir/$(basename "$gtk_entry")"
    done
    gtk_library_path="$gtk_compat_dir"

    # Point the GTK4 pkg-config libdir at the same compatibility tree so the
    # plugin does not try to copy the missing store path directly.
    gtk4_pc_dir="$(pkg-config --variable=pcfiledir gtk4 2>/dev/null || true)"
    pkgconfig_override="$dist/pkgconfig"
    # Resolve these before prepending the generated pkg-config overrides. This
    # avoids treating a compatibility copy from a previous build as the source
    # directory on repeated local AppImage builds.
    gi_typelib_source="$(pkg-config --variable=typelibdir gobject-introspection-1.0 2>/dev/null || true)"
    gi_pc_dir="$(pkg-config --variable=pcfiledir gobject-introspection-1.0 2>/dev/null || true)"
    gdk_pc_dir="$(pkg-config --variable=pcfiledir gdk-pixbuf-2.0 2>/dev/null || true)"
    gdk_binary_source="$(pkg-config --variable=gdk_pixbuf_binarydir gdk-pixbuf-2.0 2>/dev/null || true)"
    if [[ -f "$gtk4_pc_dir/gtk4.pc" ]]; then
      mkdir -p "$pkgconfig_override"
      [[ -e "$pkgconfig_override/gtk4.pc" ]] && chmod u+w "$pkgconfig_override/gtk4.pc"
      cp "$gtk4_pc_dir/gtk4.pc" "$pkgconfig_override/gtk4.pc"
      sed -i "s#^libdir=.*#libdir=$gtk_compat_dir#" "$pkgconfig_override/gtk4.pc"
      export PKG_CONFIG_PATH="$pkgconfig_override${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
    fi

    # GdkPixbuf loaders are also separate from GTK's libdir on Nix. Copy the
    # loader tree into the writable compatibility root and point its pkg-config
    # libdir there so the GTK plugin can preserve /usr/lib-relative paths.
    if [[ -d "$gdk_binary_source" && -f "$gdk_pc_dir/gdk-pixbuf-2.0.pc" ]]; then
      bash "$root/packaging/appimage/stage_gdk_pixbuf.sh" "$gdk_binary_source" "$gtk_compat_dir"
      [[ -e "$pkgconfig_override/gdk-pixbuf-2.0.pc" ]] && \
        chmod u+w "$pkgconfig_override/gdk-pixbuf-2.0.pc"
      cp "$gdk_pc_dir/gdk-pixbuf-2.0.pc" "$pkgconfig_override/gdk-pixbuf-2.0.pc"
      sed -i "s#^libdir=.*#libdir=$gtk_compat_dir#" \
        "$pkgconfig_override/gdk-pixbuf-2.0.pc"
      export PKG_CONFIG_PATH="$pkgconfig_override${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
    fi

    # The GTK plugin also copies GIRepository typelibs below its detected
    # library path. On Nix those files live in a separate, read-only store
    # output, so copy them into the same writable compatibility tree and
    # override typelibdir to keep the plugin's path substitution local.
    if [[ -d "$gi_typelib_source" ]]; then
      gi_typelib_compat_dir="$gtk_compat_dir/girepository-1.0"
      # The GTK library directory may already contain a symlink with this
      # name. Replace that store link before creating the writable copy.
      if [[ -L "$gi_typelib_compat_dir" ]]; then
        rm -f "$gi_typelib_compat_dir"
      fi
      mkdir -p "$gi_typelib_compat_dir"
      chmod -R u+w "$gi_typelib_compat_dir"
      cp -a "$gi_typelib_source"/. "$gi_typelib_compat_dir/"
      if [[ -f "$gi_pc_dir/gobject-introspection-1.0.pc" ]]; then
        mkdir -p "$pkgconfig_override"
        [[ -e "$pkgconfig_override/gobject-introspection-1.0.pc" ]] && \
          chmod u+w "$pkgconfig_override/gobject-introspection-1.0.pc"
        cp "$gi_pc_dir/gobject-introspection-1.0.pc" "$pkgconfig_override/gobject-introspection-1.0.pc"
        sed -i "s#^typelibdir=.*#typelibdir=$gi_typelib_compat_dir#" \
          "$pkgconfig_override/gobject-introspection-1.0.pc"
        export PKG_CONFIG_PATH="$pkgconfig_override${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
      fi
    fi
  fi
  export LD_GTK_LIBRARY_PATH="$gtk_library_path"
fi

# Nix's GLib development output can omit the schema directory even though its
# gio-2.0.pc advertises the store path. linuxdeploy-plugin-gtk only needs a
# valid (possibly empty) source directory here; override that one pkg-config
# variable in the writable dist tree rather than trying to write /nix/store.
glib_schemasdir="$(pkg-config --variable=schemasdir gio-2.0 2>/dev/null || true)"
if [[ -n "$glib_schemasdir" && ! -d "$glib_schemasdir" ]]; then
  schema_compat_dir="$dist/glib-schemas"
  mkdir -p "$schema_compat_dir"
  gio_pc_dir="$(pkg-config --variable=pcfiledir gio-2.0 2>/dev/null || true)"
  if [[ -f "$gio_pc_dir/gio-2.0.pc" ]]; then
    pkgconfig_override="$dist/pkgconfig"
    mkdir -p "$pkgconfig_override"
    [[ -e "$pkgconfig_override/gio-2.0.pc" ]] && chmod u+w "$pkgconfig_override/gio-2.0.pc"
    cp "$gio_pc_dir/gio-2.0.pc" "$pkgconfig_override/gio-2.0.pc"
    sed -i "s#^schemasdir=.*#schemasdir=$schema_compat_dir#" "$pkgconfig_override/gio-2.0.pc"
    export PKG_CONFIG_PATH="$pkgconfig_override${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
  fi
fi

cd "$dist"
custom_apprun="$root/packaging/appimage/AppRun"
if [[ ! -x "$custom_apprun" ]]; then
  echo "custom AppRun is missing or not executable: $custom_apprun" >&2
  exit 1
fi
linuxdeploy_args=(
  --appdir "$appdir"
  --executable "$appdir/usr/bin/lamha"
  --desktop-file "$appdir/usr/share/applications/io.github.lamha.Lamha.desktop"
  --icon-file "$appdir/usr/share/icons/hicolor/scalable/apps/io.github.lamha.Lamha.svg"
  --custom-apprun "$custom_apprun"
  --plugin gtk
)
if [[ -x "$appdir/usr/bin/wl-copy" ]]; then
  linuxdeploy_args+=(--executable "$appdir/usr/bin/wl-copy")
fi
"$linuxdeploy" "${linuxdeploy_args[@]}"

# linuxdeploy blacklists font shaping libraries even though GTK's Pango stack
# links to them directly. Include them explicitly, but resolve them from the
# same GTK runtime prefix first. Pango and HarfBuzz must come from one
# toolchain: falling back to ldconfig here can overwrite conda-forge's
# HarfBuzz with an older host copy and leave Pango with unresolved symbols.
copy_runtime_library() {
  local soname="$1"
  local source=""
  local search_path
  local search_dir
  local -a search_dirs

  for search_path in \
    "${LD_GTK_LIBRARY_PATH:-}" \
    "${LAMHA_GTK_PREFIX:+$LAMHA_GTK_PREFIX/lib}" \
    "${LD_LIBRARY_PATH:-}"; do
    [[ -n "$search_path" ]] || continue
    IFS=: read -r -a search_dirs <<< "$search_path"
    for search_dir in "${search_dirs[@]}"; do
      [[ -n "$search_dir" ]] || continue
      if [[ -f "$search_dir/$soname" ]]; then
        source="$search_dir/$soname"
        break 2
      fi
    done
  done

  if command -v ldconfig >/dev/null 2>&1; then
    if [[ -z "$source" ]]; then
      source="$(ldconfig -p 2>/dev/null | \
      awk -v name="$soname" '$1 == name {print $NF; exit}' || true)"
    fi
  fi
  if [[ -z "$source" || ! -f "$source" ]]; then
    source="$(ldd "$appdir/usr/bin/lamha" 2>/dev/null | \
      awk -v name="$soname" '$1 == name && $3 ~ /^\// {print $3; exit}')"
  fi
  if [[ -z "$source" || ! -f "$source" ]]; then
    for candidate in "/lib/$soname" "/lib64/$soname" "/usr/lib/$soname" /usr/lib/*/"$soname"; do
      if [[ -f "$candidate" ]]; then
        source="$candidate"
        break
      fi
    done
  fi
  if [[ -f "$source" ]]; then
    cp -L "$source" "$appdir/usr/lib/$soname"
    chmod 0755 "$appdir/usr/lib/$soname"
  else
    echo "Warning: could not resolve $soname for the AppImage" >&2
  fi
}
copy_runtime_library libharfbuzz.so.0
copy_runtime_library libfreetype.so.6
copy_runtime_library libfribidi.so.0
copy_runtime_library libfontconfig.so.1
copy_runtime_library libwayland-client.so.0

# The GTK plugin currently emits an unconditional GDK_BACKEND=x11 hook. Fix
# that generated hook and include xkeyboard-config before creating the image.
bash "$root/packaging/appimage/configure_gtk_runtime.sh" "$appdir"

bundle="$dist/Lamha-${arch}.AppImage"
rm -f "$bundle"
APPIMAGE_EXTRACT_AND_RUN=1 "$appimagetool" \
  --updateinformation "$UPDATE_INFORMATION" \
  "$appdir" "$bundle"
if [[ ! -f "$bundle" ]]; then
  echo "appimagetool did not write an AppImage under $dist" >&2
  exit 1
fi
named="$dist/Lamha-${version}-${arch}.AppImage"
mv -f "$bundle" "$named"
if command -v zsyncmake >/dev/null; then
  zsyncmake -u "https://github.com/Zyzto/Lamha/releases/latest/download/Lamha-${version}-${arch}.AppImage" \
    -o "${named}.zsync" "$named"
  echo "zsync written to ${named}.zsync"
fi
echo "AppImage written to $named"
