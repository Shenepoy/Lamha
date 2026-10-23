package annotate

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/diamondburned/gotk4/pkg/pango"
	"github.com/diamondburned/gotk4/pkg/pangocairo"
	"github.com/lamha-app/lamha/internal/typography"
)

func TestAnnotationSaveMatchesTextPreview(t *testing.T) {
	for _, text := range []string{"Éclair j́ — لمحة", "مُحَمَّدٌ يَكْتُبُ", "Á̂̃̄̆̇̈̉̊"} {
		for _, width := range []float64{8, 30} {
			surface := cairo.CreateImageSurface(cairo.FormatARGB32, 800, 350)
			cr := cairo.Create(surface)
			PaintText(cr, 80, 120, text, 1, 1, 1, width)
			preview := image.NewNRGBA(image.Rect(0, 0, 800, 350))
			blitCairoOver(preview, 0, 0, surface)
			saved := image.NewNRGBA(preview.Rect)
			drawPangoLabel(saved, 80, 120, text, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, width)
			if !bytes.Equal(preview.Pix, saved.Pix) {
				t.Errorf("saved text differs from preview for %q at width %v", text, width)
			}
		}
	}
}

func TestFontlessLocaleRendering(t *testing.T) {
	if os.Getenv("LAMHA_FONT_TEST_CHILD") == "1" {
		t.Cleanup(typography.Cleanup)
		surface := cairo.CreateImageSurface(cairo.FormatARGB32, 640, 120)
		cr := cairo.Create(surface)
		if os.Getenv("LAMHA_FONT_WARM_MAP") == "1" {
			layout := pangocairo.CreateLayout(cr)
			desc := pango.NewFontDescription()
			desc.SetFamily(typography.Family)
			layout.SetFontDescription(desc)
			layout.SetText("Lamha لمحة")
			_ = layout.UnknownGlyphsCount()
		}
		for index, text := range []string{"Lamha 123 — screenshot", "لمحة ١٢٣ — مرحبًا", "Lamha لمحة 2026"} {
			layout := newTextLayout(cr, text, 24)
			set := layout.Context().LoadFontset(layout.FontDescription(), pango.LanguageFromString("ar"))
			if pango.BaseFont(pango.BaseFontset(set).Font('A')).Describe().Family() != typography.LatinFamily ||
				pango.BaseFont(pango.BaseFontset(set).Font('م')).Describe().Family() != typography.ArabicFamily {
				t.Error("host fonts replaced a bundled font")
			}
			if missing := layout.UnknownGlyphsCount(); missing != 0 {
				t.Errorf("%q has %d missing glyphs without host fonts", text, missing)
			}
			PaintText(cr, 10, float64(index*36), text, 1, 1, 1, 8)
		}
		surface.Flush()
		fmt.Printf("FONT-PIXELS %x\n", sha256.Sum256(surface.Data()))
		return
	}
	baseline := ""
	for _, profile := range []struct{ locale, mode string }{
		{"C", "normal"}, {"en_US.UTF-8", "normal"}, {"ar_SA.UTF-8", "normal"}, {"ja_JP.UTF-8", "normal"},
		{"en_US.UTF-8", "blocked-cache"}, {"ar_SA.UTF-8", "stale-fontconfig"},
		{"en_US.UTF-8", "warm-font-map"},
	} {
		t.Run(profile.locale+"/"+profile.mode, func(t *testing.T) {
			dir := t.TempDir()
			config := filepath.Join(dir, "fonts.conf")
			if err := os.WriteFile(config, []byte("<fontconfig><dir>"+dir+"/empty</dir><cachedir>"+dir+"/cache</cachedir></fontconfig>"), 0600); err != nil {
				t.Fatal(err)
			}
			cache := dir
			if profile.mode == "blocked-cache" {
				cache = filepath.Join(dir, "not-a-directory")
				if err := os.WriteFile(cache, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if profile.mode == "stale-fontconfig" {
				config = filepath.Join(dir, "missing-ci-prefix", "fonts.conf")
			}
			command := exec.Command(os.Args[0], "-test.run=^TestFontlessLocaleRendering$", "-test.count=1")
			command.Env = append(os.Environ(), "LAMHA_FONT_TEST_CHILD=1", "FONTCONFIG_FILE="+config, "FONTCONFIG_PATH="+dir, "XDG_CACHE_HOME="+cache, "LANG="+profile.locale, "LC_ALL="+profile.locale, "LANGUAGE="+profile.locale)
			if profile.mode == "warm-font-map" {
				command.Env = append(command.Env, "LAMHA_FONT_WARM_MAP=1")
			}
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("isolated font rendering: %v\n%s", err, output)
			}
			fingerprint := ""
			for _, line := range strings.Split(string(output), "\n") {
				if strings.HasPrefix(line, "FONT-PIXELS ") {
					fingerprint = line
				}
			}
			if fingerprint == "" {
				t.Fatal("missing font rendering fingerprint")
			}
			if baseline == "" {
				baseline = fingerprint
			} else if fingerprint != baseline {
				t.Fatalf("system locale or font paths changed rendered text\n%s", output)
			}
		})
	}
}
