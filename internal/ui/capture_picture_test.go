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
	"github.com/diamondburned/gotk4/pkg/gio/v2"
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
	for _, format := range []string{"png", "jpeg", "jxl", "avif"} {
		path := filepath.Join(t.TempDir(), "preview."+format)
		if err := capture.WriteImage(path, image.NewNRGBA(image.Rect(0, 0, 240, 150)), format); err != nil {
			t.Fatal(err)
		}
		picture := gtk.NewPicture()
		loadCapturePicture(picture, path, false)
		pumpUntil(func() bool { return picture.Paintable() != nil })
		if picture.Paintable().IntrinsicWidth() != 240 {
			t.Fatalf("%s preview has wrong size", format)
		}
		cancelThumbnail := loadCapturePicture(picture, path, true)
		pumpUntil(func() bool { return picture.Paintable() != nil })
		if picture.Paintable().IntrinsicWidth() != 160 || picture.Paintable().IntrinsicHeight() != 100 {
			t.Fatalf("%s thumbnail was not resized", format)
		}
		cancelThumbnail()
		if picture.Paintable() != nil {
			t.Fatalf("%s thumbnail still held pixels after its row was released", format)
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

func TestCaptureHistoryReleasesImagesWhenHidden(t *testing.T) {
	if os.Getenv("LAMHA_TEST_IMAGE_PREVIEWS") != "1" {
		t.Skip("requires a GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()

	store, err := capture.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Directory(), "source.png")
	if err := capture.WritePNG(path, image.NewNRGBA(image.Rect(0, 0, 640, 400))); err != nil {
		t.Fatal(err)
	}
	app := gtk.NewApplication("io.github.lamha.HistoryTest", gio.ApplicationNonUnique)
	if err := app.Register(t.Context()); err != nil {
		t.Fatal(err)
	}
	w := &Window{window: gtk.NewApplicationWindow(app), store: store}
	defer w.window.Destroy()
	w.build()
	w.Present()
	if w.preview.Paintable() == nil || w.history.RowAtIndex(0) == nil {
		t.Fatal("opening history did not load the capture")
	}

	w.Hide()
	if w.preview.Paintable() != nil || w.history.RowAtIndex(0) != nil || w.historyLoaded {
		t.Fatal("closing to the tray retained the preview or thumbnail rows")
	}
	if w.lastCapture == nil || w.lastCapture.Path != path {
		t.Fatal("closing to the tray lost the latest capture")
	}

	w.Present()
	if w.preview.Paintable() == nil || w.history.RowAtIndex(0) == nil {
		t.Fatal("reopening history did not restore the capture")
	}
	w.Hide()
}
