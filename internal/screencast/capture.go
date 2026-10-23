//go:build linux

package screencast

import (
	"context"
	"fmt"
	"image"

	"github.com/lamha-app/lamha/internal/capture"
	"github.com/lamha-app/lamha/internal/portal"
)

// CaptureWindow asks the desktop portal to let the user select exactly one
// application window and returns its first PipeWire frame as an RGBA image.
// The portal owns the consent UI; parentWindow may be empty for a background
// capture or a Wayland xdg-foreign handle for an app-owned dialog.
func CaptureWindow(ctx context.Context, parentWindow string) (*image.RGBA, error) {
	session, err := portal.NewClient().ScreenCastWindow(ctx, parentWindow)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	return capturePipeWireFrame(ctx, int(session.PipeWireRemote), session.Stream.NodeID)
}

// CaptureMonitor asks the desktop portal for one monitor stream and returns
// its first PipeWire frame. Callers can then perform their own cursor/window
// hit-test over the complete monitor image. This keeps the compositor-owned
// consent step while avoiding the portal's window-list UI for the final pick.
func CaptureMonitor(ctx context.Context, parentWindow string) (*image.RGBA, error) {
	session, err := portal.NewClient().ScreenCastMonitor(ctx, parentWindow)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	return capturePipeWireFrame(ctx, int(session.PipeWireRemote), session.Stream.NodeID)
}

// CaptureWindowToFile is the small standalone-program API: it writes the
// selected window as a PNG at path after the portal and PipeWire handshakes
// complete. A temporary file prevents callers from being left with a partial
// image if encoding fails.
func CaptureWindowToFile(ctx context.Context, parentWindow, path string) error {
	if path == "" {
		return fmt.Errorf("window capture output path is empty")
	}
	frame, err := CaptureWindow(ctx, parentWindow)
	if err != nil {
		return err
	}

	// Stage beside the destination so atomic rename also works when the
	// output directory is on a different filesystem from the system temp dir.
	return capture.WritePNG(path, frame)
}
