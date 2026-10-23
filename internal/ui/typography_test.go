package ui

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/diamondburned/gotk4/pkg/pango"
	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/i18n"
	"github.com/lamha-app/lamha/internal/typography"
)

// Run on an isolated display. This test changes no desktop font settings and
// intentionally hides system fonts to exercise the bundled fallback alone.
func TestBundledUITypography(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TYPOGRAPHY") != "1" {
		t.Skip("requires an isolated GTK display")
	}
	if os.Getenv("LAMHA_TEST_UI_FONT_CHILD") != "1" {
		command := exec.Command(os.Args[0], "-test.run=^TestBundledUITypography$")
		command.Env = append(os.Environ(), "LAMHA_TEST_UI_FONT_CHILD=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("isolated typography test: %v\n%s", err, output)
		}
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	directory := t.TempDir()
	config := filepath.Join(directory, "fonts.conf")
	if err := os.WriteFile(config, []byte("<fontconfig><dir>"+directory+"/empty</dir><cachedir>"+directory+"/cache</cachedir></fontconfig>"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FONTCONFIG_FILE", config)
	t.Setenv("FONTCONFIG_PATH", directory)
	t.Setenv("XDG_CACHE_HOME", directory)
	gtk.Init()
	// An unavailable host family and large accessibility size must not change
	// our chosen faces or get replaced by a hard-coded smaller application size.
	gtk.SettingsGetDefault().SetObjectProperty("gtk-font-name", "Missing System Family 22")
	reference := gtk.NewLabel("Reference")
	referenceSize := reference.PangoContext().FontDescription().Size()
	ensureTypography()
	defer typography.Cleanup()
	defer i18n.SetLanguage("system")
	for _, language := range []string{"en", "ar"} {
		i18n.SetLanguage(language)
		label := gtk.NewLabel("Lamha — لمحة 123 Éclair")
		if missing := label.Layout().UnknownGlyphsCount(); missing != 0 {
			t.Fatalf("%s UI has %d missing glyphs", language, missing)
		}
		description := label.PangoContext().FontDescription()
		if !strings.Contains(description.Family(), typography.LatinFamily) {
			t.Fatalf("host font replaced UI family: %s", description.Family())
		}
		if description.Size() != referenceSize {
			t.Fatalf("desktop font size changed: got %d want %d", description.Size(), referenceSize)
		}
		mono := gtk.NewLabel("/tmp/لمحة-2026.png")
		mono.AddCSSClass("monospace")
		if mono.Layout().UnknownGlyphsCount() != 0 || !strings.Contains(mono.PangoContext().FontDescription().Family(), typography.MonoFamily) {
			t.Fatal("monospace fallback did not use bundled fonts")
		}
		host := gtk.NewOverlay()
		var input textInput
		input.start(host, annotate.Fit(200, 100, 200, 100), annotate.Point{X: 20, Y: 20}, annotate.RGB(0xffffff), 8, "مرحبا Lamha", -1, nil)
		attributes := input.entry.Attributes().String()
		wantSize := int(math.Round(annotationEntrySize(input.entry, 8, 1) * pango.SCALE))
		if !strings.Contains(attributes, typography.LatinFamily) || !strings.Contains(attributes, "bold") || !strings.Contains(attributes, strconv.Itoa(wantSize)) {
			t.Fatalf("annotation entry font differs from export: %s (expected size %d)", attributes, wantSize)
		}
		input.cancel()
	}
}
