package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/lamha-app/lamha/internal/capture"
)

func TestClipboardMIMEFollowsImageBytes(t *testing.T) {
	// Imported images or older annotation saves can have mismatched extensions.
	path := filepath.Join(t.TempDir(), "capture.jpg")
	if err := capture.WritePNG(path, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := imageClipboardMIME(path, data); got != "image/png" {
		t.Fatalf("PNG clipboard bytes offered as %s", got)
	}
}

func TestClipboardMIMEFallback(t *testing.T) {
	if got := imageClipboardMIME("capture.jpg", nil); got != "image/jpeg" {
		t.Fatalf("JPEG fallback = %s", got)
	}
	if got := imageClipboardMIME("capture", nil); got != "image/png" {
		t.Fatalf("unknown extension fallback = %s", got)
	}
}
