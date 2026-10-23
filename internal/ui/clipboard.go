package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
)

// copyImageFile publishes an image from a focused app window on the GTK thread.
func copyImageFile(path string) error {
	return copyImageFileForCapture(path)
}

// copyCapturedImage must run before dismissing the focused capture overlay.
// Publishing after an asynchronous disk save can lose Wayland selection focus.
func copyCapturedImage(img image.Image) error {
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		return fmt.Errorf("encode clipboard image: %w", err)
	}
	return copyClipboardBytes(data.Bytes(), "image/png")
}

// copyImageFileForCapture runs on the GTK thread with a focused app window.
func copyImageFileForCapture(path string) error {
	// Use PNG on the clipboard for compatibility with applications that
	// cannot paste JPEG XL or AVIF, while retaining the selected file format.
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jxl", ".avif":
		pixels, err := decodeCapturePixels(path)
		if err != nil {
			return fmt.Errorf("decode image for clipboard: %w", err)
		}
		return copyCapturedImage(pixels)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read image for clipboard: %w", err)
	}
	if len(data) == 0 {
		return fmt.Errorf("image for clipboard is empty")
	}
	return copyClipboardBytes(data, imageClipboardMIME(path, data))
}

func copyText(text string) error {
	if isWaylandClipboard() {
		return copyClipboardBytes([]byte(text), "text/plain;charset=utf-8")
	}
	display := gdk.DisplayGetDefault()
	if display == nil {
		return fmt.Errorf("no display is available for the clipboard")
	}
	display.Clipboard().SetText(text)
	return nil
}

func copyClipboardBytes(data []byte, mimeType string) error {
	if strings.HasPrefix(mimeType, "image/") {
		// Clipboard Indicator probes text formats even for image-only offers.
		// wl-copy 2.3.0 answers unsupported requests with its payload too, so
		// history stores PNG as text. GDK rejects mismatched MIME requests.
		// Never fall back to wl-copy for images.
		return copyWithGDK(data, mimeType)
	}
	if isWaylandClipboard() {
		if err := copyWithWaylandCLI(data, mimeType); err == nil {
			log.Printf("clipboard: copied %d bytes as %s via wl-copy", len(data), mimeType)
			return nil
		} else {
			log.Printf("clipboard: wl-copy unavailable or failed; trying GDK: %v", err)
			if gdkErr := copyWithGDK(data, mimeType); gdkErr == nil {
				return nil
			} else {
				return fmt.Errorf("Wayland clipboard failed (wl-copy: %v; GDK: %v)", err, gdkErr)
			}
		}
	}

	if err := copyWithGDK(data, mimeType); err != nil {
		return err
	}
	return nil
}

// isWaylandClipboard reports whether the current desktop exposes a Wayland
// clipboard. Checking both the live GDK display and the environment keeps the
// helper useful before a window has been mapped.
func isWaylandClipboard() bool {
	if display := gdk.DisplayGetDefault(); display != nil {
		if strings.HasPrefix(strings.ToLower(display.Name()), "wayland") {
			return true
		}
	}
	return os.Getenv("WAYLAND_DISPLAY") != ""
}

// copyWithWaylandCLI is used for text. wl-copy chooses data-control when
// available, otherwise obtains an input serial through a popup surface.
func copyWithWaylandCLI(data []byte, mimeType string) error {
	path, err := exec.LookPath("wl-copy")
	if err != nil {
		return fmt.Errorf("find wl-copy: %w", err)
	}

	command := exec.Command(path, "--type", mimeType)
	command.Stdin = bytes.NewReader(data)
	// wl-copy forks a long-lived clipboard owner by default. Do not give the
	// command a pipe-backed stdout/stderr: the forked owner inherits those
	// descriptors and CombinedOutput would wait for the owner to exit instead
	// of returning when the copy request has been accepted.
	// Leave these nil so os/exec connects them directly to /dev/null. Using
	// io.Discard would make os/exec create another pipe, which the forked owner
	// would inherit and keep open as well.
	command.Stdout = nil
	command.Stderr = nil
	if err := command.Run(); err != nil {
		return fmt.Errorf("run wl-copy: %w", err)
	}
	return nil
}

func copyWithGDK(data []byte, mimeType string) error {
	display := gdk.DisplayGetDefault()
	if display == nil {
		return fmt.Errorf("no display is available for the clipboard")
	}

	clipboard := display.Clipboard()
	providers := []*gdk.ContentProvider{
		gdk.NewContentProviderForBytes(mimeType, glib.NewBytes(data)),
	}
	if mimeType == "text/plain;charset=utf-8" {
		providers = append(providers, gdk.NewContentProviderForBytes("text/plain", glib.NewBytes(data)))
	}
	provider := providers[0]
	if len(providers) > 1 {
		provider = gdk.NewContentProviderUnion(providers)
	}
	if !clipboard.SetContent(provider) {
		return fmt.Errorf("GDK rejected %s clipboard content", mimeType)
	}
	return nil
}
