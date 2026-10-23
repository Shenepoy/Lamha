package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/lamha-app/lamha/internal/capture"
	"github.com/lamha-app/lamha/internal/i18n"
	"github.com/lamha-app/lamha/internal/prefs"
)

func TestDecodeModernCapturePixels(t *testing.T) {
	for _, format := range []string{"jxl", "avif"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "preview."+format)
			img := image.NewNRGBA(image.Rect(0, 0, 12, 10))
			img.SetNRGBA(2, 2, color.NRGBA{R: 100, G: 50, B: 150, A: 128})
			if err := capture.WriteImage(path, img, format); err != nil {
				t.Fatal(err)
			}
			pixels, err := decodeCapturePixels(path)
			if err != nil {
				t.Fatal(err)
			}
			if pixels.Bounds() != img.Bounds() || pixels.NRGBAAt(2, 2).A != 128 {
				t.Fatalf("preview lost image dimensions or alpha: %v, %+v", pixels.Bounds(), pixels.NRGBAAt(2, 2))
			}
		})
	}
}

// Run on an isolated display: this creates GTK objects without opening windows
// or changing the clipboard. Normal headless unit tests skip it.
func TestModernCapturePictures(t *testing.T) {
	if os.Getenv("LAMHA_TEST_IMAGE_PREVIEWS") != "1" {
		t.Skip("requires a GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer i18n.SetLanguage("system")
	findFormat := func(root gtk.Widgetter) *gtk.DropDown {
		var dropdown *gtk.DropDown
		visitWidgets(root, func(widget gtk.Widgetter) {
			obj := coreglib.BaseObject(widget).WalkCast(func(obj coreglib.Objector) bool {
				_, ok := obj.(*gtk.Label)
				return ok
			})
			label, ok := obj.(*gtk.Label)
			if !ok || label.Label() != i18n.T("File format") {
				return
			}
			row := gtk.BaseWidget(label.Parent()).Parent()
			obj = coreglib.BaseObject(gtk.BaseWidget(row).LastChild()).WalkCast(func(obj coreglib.Objector) bool {
				_, ok := obj.(*gtk.DropDown)
				return ok
			})
			dropdown, _ = obj.(*gtk.DropDown)
		})
		return dropdown
	}
	w := &Window{status: gtk.NewLabel("")}
	for _, language := range []string{"en", "ar"} {
		i18n.SetLanguage(language)
		dropdown := findFormat(w.buildSettingsBody())
		if dropdown == nil {
			t.Fatalf("%s format selector is missing", language)
		}
		for index, choice := range saveFormatChoices {
			dropdown.SetSelected(uint(index))
			if prefs.Current().SaveFormat() != choice.value {
				t.Fatalf("%s selector did not apply %s", language, choice.value)
			}
			rebuilt := findFormat(w.buildSettingsBody())
			if rebuilt == nil || rebuilt.Selected() != uint(index) {
				t.Fatalf("%s selector did not restore %s", language, choice.value)
			}
		}
	}
	pumpUntil := func(ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !ready() && time.Now().Before(deadline) {
			for glib.MainContextDefault().Iteration(false) {
			}
			time.Sleep(time.Millisecond)
		}
		if !ready() {
			t.Fatal("image preview did not finish")
		}
	}
	for _, format := range []string{"jxl", "avif"} {
		path := filepath.Join(t.TempDir(), "preview."+format)
		if err := capture.WriteImage(path, image.NewNRGBA(image.Rect(0, 0, 200, 120)), format); err != nil {
			t.Fatal(err)
		}
		picture := gtk.NewPicture()
		loadCapturePicture(picture, path, false)
		pumpUntil(func() bool { return picture.Paintable() != nil })
		if picture.Paintable().IntrinsicWidth() != 200 {
			t.Fatalf("%s preview has wrong size", format)
		}
		loadCapturePicture(picture, path, true)
		pumpUntil(func() bool { return picture.Paintable() != nil })
		if picture.Paintable().IntrinsicWidth() != 160 || picture.Paintable().IntrinsicHeight() != 100 {
			t.Fatalf("%s thumbnail was not resized", format)
		}
		cancel := loadCapturePicture(picture, path, false)
		cancel()
		picture.SetPaintable(gdk.NewMemoryTexture(7, 5, gdk.MemoryR8G8B8A8, glib.NewBytes(make([]byte, 7*5*4)), 7*4))
		// Drain background work; a cancelled request must leave the new image.
		for until := time.Now().Add(100 * time.Millisecond); time.Now().Before(until); {
			for glib.MainContextDefault().Iteration(false) {
			}
			time.Sleep(time.Millisecond)
		}
		if picture.Paintable().IntrinsicWidth() != 7 {
			t.Fatalf("%s cancelled preview replaced the selected image", format)
		}
	}
}
