package ui

import (
	"bytes"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/capture"
)

func TestEachCaptureSavesOnFirstEnter(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT_POINTER") != "1" {
		t.Skip("requires isolated Xvfb and XTest")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	store, err := capture.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent := &Window{
		window: &gtk.ApplicationWindow{Window: *gtk.NewWindow()},
		store:  store, status: gtk.NewLabel(""), spinner: gtk.NewSpinner(),
		captureArea: gtk.NewButton(), captureWindow: gtk.NewButton(), captureScreen: gtk.NewButton(),
		delay:   gtk.NewDropDownFromStrings([]string{"None"}),
		preview: gtk.NewPicture(), previewStack: gtk.NewStack(), copyButton: gtk.NewButton(), annotateBtn: gtk.NewButton(),
	}
	defer parent.window.Destroy()
	parent.previewStack.AddNamed(parent.preview, "image")
	for index := range 3 {
		path := filepath.Join(t.TempDir(), "source.png")
		if err := capture.WritePNG(path, image.NewNRGBA(image.Rect(0, 0, 100, 100))); err != nil {
			t.Fatal(err)
		}
		doc, err := annotate.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		window := gtk.NewWindow()
		window.SetDefaultSize(727, 400)
		canvas := gtk.NewDrawingArea()
		canvas.SetFocusable(true)
		host := gtk.NewOverlay()
		host.SetChild(canvas)
		window.SetChild(host)
		overlay := &captureOverlay{parent: parent, window: window, canvas: canvas, host: host,
			doc: doc, selection: image.Rect(0, 0, 100, 100), copyOnSave: gtk.NewToggleButton(), status: gtk.NewLabel(""),
			selected: -1}
		overlay.refreshSurface()
		surface := overlay.surface
		defer window.Destroy()
		parent.pushOverlay(overlay)
		overlay.bindKeys()
		window.Present()
		settleTextLayout()
		if index == 2 {
			overlay.text.begin(host, annotate.Fit(100, 100, 727, 400), annotate.Point{X: 50, Y: 50}, annotate.RGB(0xe11d48), 8, nil)
			overlay.text.entry.SetText("Save text with one Enter")
			settleTextLayout()
		}
		command := exec.Command("python3", filepath.Join("testdata", "text_pointer.py"), "enter")
		var output bytes.Buffer
		command.Stderr = &output
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- command.Wait() }()
		finished := false
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			for events := 0; events < 100 && glib.MainContextDefault().Iteration(false); events++ {
			}
			if !finished {
				select {
				case err := <-done:
					finished = true
					if err != nil {
						t.Fatalf("key injection: %v: %s", err, output.String())
					}
				default:
				}
			}
			items, err := store.List()
			if err != nil {
				t.Fatal(err)
			}
			if finished && len(items) == index+1 && !parent.busy {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if !finished {
			command.Process.Kill()
			t.Fatal("key injection timed out")
		}
		items, err := store.List()
		if err != nil || len(items) != index+1 {
			t.Fatalf("capture %d: one Enter saved %d captures; want %d (held=%v): %v", index+1, len(items), index+1, parent.captureActionHeld, err)
		}
		if overlay.doc != nil || overlay.canvas != nil || overlay.surface != nil || surface.Native() != 0 {
			t.Fatal("completed capture retained its document, drawing area or Cairo surface")
		}
		if index == 2 && doc.Len() != 1 {
			t.Fatal("Enter saved without committing the active text")
		}
	}
}

func TestClosingEditorReleasesRenderedImage(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires an isolated GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	path := filepath.Join(t.TempDir(), "source.png")
	if err := capture.WritePNG(path, image.NewNRGBA(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	parent := &Window{window: &gtk.ApplicationWindow{Window: *gtk.NewWindow()}, status: gtk.NewLabel("")}
	defer parent.window.Destroy()

	parent.openEditor(path)
	editor := parent.editor
	surface := editor.surface
	editor.window.Close()
	if parent.editor != nil || editor.doc != nil || editor.canvas != nil || editor.surface != nil || surface.Native() != 0 {
		t.Fatal("closed editor retained its document, drawing area or Cairo surface")
	}
}
