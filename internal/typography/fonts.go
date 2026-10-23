// Package typography provides process-local fonts for UI and screenshot text.
package typography

/*
#cgo pkg-config: fontconfig pangocairo pangoft2
#include <fontconfig/fontconfig.h>
#include <pango/pangocairo.h>
#include <pango/pangofc-fontmap.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

// Give bundled fonts private, process-local family names. Host font versions,
// language preferences and generic-family aliases cannot replace these faces.
static int lamha_add_font(const char *path, const char *family) {
    FcConfig *config = FcConfigGetCurrent();
    if (config == NULL) return 0;
    if (!FcConfigAppFontAddFile(config, (const FcChar8 *)path)) return 0;
    FcFontSet *fonts = FcConfigGetFonts(config, FcSetApplication);
    if (fonts == NULL) return 0;
    int found = 0;
    for (int i = 0; i < fonts->nfont; i++) {
        FcChar8 *file = NULL;
        FcPattern *font = fonts->fonts[i];
        if (FcPatternGetString(font, FC_FILE, 0, &file) != FcResultMatch ||
            strcmp((const char *)file, path) != 0) continue;
        FcPatternDel(font, FC_FAMILY);
        FcPatternDel(font, FC_FAMILYLANG);
        if (!FcPatternAddString(font, FC_FAMILY, (const FcChar8 *)family)) return 0;
        FcPatternAddString(font, FC_FAMILYLANG, (const FcChar8 *)"en");
        found = 1;
    }
    return found;
}

// Keep cairo_font_options_t entirely native. gotk4's generated PangoCairo
// setter marshals this boxed Cairo type as a different struct representation.
static void lamha_annotation_font_options(uintptr_t context) {
    cairo_font_options_t *options = cairo_font_options_create();
    cairo_font_options_set_antialias(options, CAIRO_ANTIALIAS_GRAY);
    cairo_font_options_set_hint_style(options, CAIRO_HINT_STYLE_NONE);
    cairo_font_options_set_hint_metrics(options, CAIRO_HINT_METRICS_OFF);
    pango_cairo_context_set_font_options((PangoContext *)context, options);
    cairo_font_options_destroy(options);
}

static void lamha_fonts_changed(void) {
    PangoFontMap *map = pango_cairo_font_map_get_default();
    if (PANGO_IS_FC_FONT_MAP(map))
        pango_fc_font_map_config_changed(PANGO_FC_FONT_MAP(map));
}
*/
import "C"

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/diamondburned/gotk4/pkg/pango"
)

// ConfigureAnnotationLayout gives exported pixels stable, grayscale rendering
// independent of host LCD/subpixel and hinting preferences.
func ConfigureAnnotationLayout(layout *pango.Layout) {
	ConfigureAnnotationContext(layout.Context())
	layout.ContextChanged()
}

// ConfigureAnnotationContext lets native editable text use the same font
// metrics and antialiasing as the exported annotation renderer.
func ConfigureAnnotationContext(context *pango.Context) {
	C.lamha_annotation_font_options(C.uintptr_t(context.Native()))
	runtime.KeepAlive(context)
}

const (
	LatinFamily  = "Lamha Sans"
	ArabicFamily = "Lamha Sans Arabic"
	MonoFamily   = "Lamha Mono"
	Family       = LatinFamily + ", " + ArabicFamily + ", sans-serif"
)

// Fonts and license are embedded in both the standalone binary and AppImage.
//
//go:embed fonts/*.ttf fonts/OFL.txt
var bundledFonts embed.FS

var (
	initOnce           sync.Once
	reportOnce         sync.Once
	initErr            error
	temporaryDirectory string
)

// Initialize registers bundled fonts before GTK or Pango creates a font map.
// Registration is local to this process; no system fonts or settings change.
func Initialize() error {
	initOnce.Do(func() { initErr = initialize() })
	return initErr
}

// Ensure allows rendering to fall back to system fonts if both font extraction
// locations are unavailable, while reporting the original error only once.
func Ensure() {
	reportOnce.Do(func() {
		if err := Initialize(); err != nil {
			log.Printf("bundled fonts unavailable; using system fallback: %v", err)
		}
	})
}

func initialize() error {
	files, err := bundledFonts.ReadDir("fonts")
	if err != nil {
		return err
	}
	directory := ""
	if cache, err := os.UserCacheDir(); err == nil && filepath.IsAbs(cache) {
		candidate := filepath.Join(cache, "lamha", "fonts")
		if err := os.MkdirAll(candidate, 0700); err == nil {
			directory = candidate
		}
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".ttf") {
			continue
		}
		data, err := bundledFonts.ReadFile("fonts/" + file.Name())
		if err != nil {
			return err
		}
		path := ""
		if directory != "" {
			path, err = materializeFont(directory, file.Name(), data)
		}
		if directory == "" || err != nil {
			if temporaryDirectory == "" {
				temporaryDirectory, err = os.MkdirTemp("", "lamha-fonts-*")
				if err != nil {
					return fmt.Errorf("create font fallback directory: %w", err)
				}
			}
			path, err = materializeFont(temporaryDirectory, file.Name(), data)
			if err != nil {
				return err
			}
		}
		family := LatinFamily
		if strings.HasPrefix(file.Name(), "NotoSansArabic-") {
			family = ArabicFamily
		}
		if strings.HasPrefix(file.Name(), "NotoSansMono-") {
			family = MonoFamily
		}
		cpath, cfamily := C.CString(path), C.CString(family)
		added := C.lamha_add_font(cpath, cfamily)
		C.free(unsafe.Pointer(cpath))
		C.free(unsafe.Pointer(cfamily))
		if added == 0 {
			return fmt.Errorf("register bundled font %s", file.Name())
		}
	}
	// Recover if a toolkit consumer created its default map before us.
	C.lamha_fonts_changed()
	return nil
}

func materializeFont(directory, name string, data []byte) (string, error) {
	digest := sha256.Sum256(data)
	path := filepath.Join(directory, fmt.Sprintf("%x-%s", digest[:8], name))
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return path, nil
	}
	file, err := os.CreateTemp(directory, ".font-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err != nil {
		file.Close()
		return "", err
	}
	if err = file.Chmod(0644); err != nil {
		file.Close()
		return "", err
	}
	if err = file.Close(); err != nil {
		return "", err
	}
	if err = os.Rename(file.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

// Cleanup removes only the temporary fallback, after all rendering has stopped.
func Cleanup() {
	if temporaryDirectory != "" {
		_ = os.RemoveAll(temporaryDirectory)
	}
}
