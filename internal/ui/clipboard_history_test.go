package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// Opt-in desktop integration test: changes the live clipboard and adds a tiny
// test image to Clipboard Indicator history. Never modifies the extension/cache.
func TestClipboardHistoryImage(t *testing.T) {
	if os.Getenv("LAMHA_TEST_CLIPBOARD_HISTORY") != "1" {
		t.Skip("requires a live Wayland desktop with Clipboard Indicator")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	w := gtk.NewWindow()
	w.SetTitle("Lamha clipboard test")
	w.SetDefaultSize(240, 80)
	w.Present()
	defer w.Destroy()
	pump := func() {
		for glib.MainContextDefault().Iteration(false) {
		}
	}
	for until := time.Now().Add(500 * time.Millisecond); time.Now().Before(until); {
		pump()
		time.Sleep(5 * time.Millisecond)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	marker := fmt.Sprintf("lamha-history-test-%d", time.Now().UnixNano())
	// PNG readers ignore trailing bytes; the marker identifies only this fixture.
	data.WriteString(marker)
	path := filepath.Join(t.TempDir(), "capture.png")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyImageFileForCapture(path); err != nil {
		t.Fatal(err)
	}
	// The clipboard handoff must precede overlay dismissal; history must still
	// be able to request the image after the window loses focus.
	w.SetVisible(false)
	for until := time.Now().Add(100 * time.Millisecond); time.Now().Before(until); {
		pump()
		time.Sleep(5 * time.Millisecond)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	registry := filepath.Join(cache, "clipboard-indicator@tudmotu.com", "registry.txt")
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
		pump()
		raw, err := os.ReadFile(registry)
		if err != nil {
			t.Fatal(err)
		}
		var entries []struct{ Mimetype, Contents string }
		if json.Unmarshal(raw, &entries) == nil {
			for _, e := range entries {
				if strings.Contains(e.Contents, marker) {
					t.Fatalf("PNG cached as %s: history restoration would paste binary as text", e.Mimetype)
				}
				if e.Mimetype == "image/png" {
					cached, err := os.ReadFile(e.Contents)
					if err == nil && bytes.Equal(cached, data.Bytes()) {
						t.Log("history retained image/png and exact PNG bytes")
						return
					}
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("test image did not reach clipboard history")
}
