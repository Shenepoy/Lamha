# Sourced by the GTK runtime hook. Keep valid explicit configurations, but
# recover from paths inherited from a different installation or build machine.
lamha_fontconfig_file_usable() {
    [ -n "${FONTCONFIG_FILE:-}" ] || return 1
    [ -f "$FONTCONFIG_FILE" ] && [ -r "$FONTCONFIG_FILE" ] && return 0
    case "$FONTCONFIG_FILE" in /*) return 1 ;; esac
    lamha_font_paths="${FONTCONFIG_PATH:-}"
    while [ -n "$lamha_font_paths" ]; do
        lamha_font_path="${lamha_font_paths%%:*}"
        case "$lamha_font_paths" in
            *:*) lamha_font_paths="${lamha_font_paths#*:}" ;;
            *) lamha_font_paths= ;;
        esac
        [ -f "$lamha_font_path/$FONTCONFIG_FILE" ] && [ -r "$lamha_font_path/$FONTCONFIG_FILE" ] && return 0
    done
    for lamha_font_path in "$APPDIR/usr/etc/fonts" "$APPDIR/etc/fonts" /etc/fonts; do
        if [ -f "$lamha_font_path/$FONTCONFIG_FILE" ] && [ -r "$lamha_font_path/$FONTCONFIG_FILE" ]; then
            export FONTCONFIG_FILE="$lamha_font_path/$FONTCONFIG_FILE"
            return 0
        fi
    done
    return 1
}

lamha_fontconfig_path_usable() {
    lamha_font_paths="${FONTCONFIG_PATH:-}"
    while [ -n "$lamha_font_paths" ]; do
        lamha_font_path="${lamha_font_paths%%:*}"
        case "$lamha_font_paths" in
            *:*) lamha_font_paths="${lamha_font_paths#*:}" ;;
            *) lamha_font_paths= ;;
        esac
        [ -d "$lamha_font_path" ] && return 0
    done
    return 1
}

if ! lamha_fontconfig_file_usable; then
    for fontconfig_file in \
        "$APPDIR/usr/etc/fonts/fonts.conf" \
        "$APPDIR/etc/fonts/fonts.conf" \
        /etc/fonts/fonts.conf; do
        if [ -r "$fontconfig_file" ]; then
            export FONTCONFIG_FILE="$fontconfig_file"
            break
        fi
    done
fi
if ! lamha_fontconfig_path_usable; then
    for fontconfig_path in "$APPDIR/usr/etc/fonts" "$APPDIR/etc/fonts" /etc/fonts; do
        if [ -d "$fontconfig_path" ]; then
            export FONTCONFIG_PATH="$fontconfig_path"
            break
        fi
    done
fi
unset lamha_font_paths lamha_font_path
unset -f lamha_fontconfig_file_usable lamha_fontconfig_path_usable
