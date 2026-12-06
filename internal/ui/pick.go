package ui

import (
	"context"
	"errors"
	"image"
	"log"
	"os"
	"time"

	"github.com/diamondburned/gotk4/pkg/core/glib"

	"github.com/lamha-app/lamha/internal/grab"
	"github.com/lamha-app/lamha/internal/i18n"
	"github.com/lamha-app/lamha/internal/portal"
)

type pickerFrame struct {
	source grab.WindowFrame
	bounds image.Rectangle
}

// StartWindowPick starts Lamha's cursor-based window picker. A silent Wayland
// screenshot supplies the monitor pixels, while AT-SPI metadata drives the
// pointer hit-test locally; no GNOME window-list picker is shown.
func (w *Window) StartWindowPick() {
	w.StartCapture(CaptureWindow)
}

func (w *Window) startWindowCapture(ctx context.Context, delay time.Duration, mon image.Rectangle) {
	if w.captureTrace == nil {
		w.captureTrace = newCaptureTrace()
	}
	w.captureTrace.log("window", "request cursor picker monitor=%v", !mon.Empty())

	if delay > 0 {
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			w.captureFailed(ctx.Err())
			return
		}
		timer.Stop()
	}

	// Query window geometry while the desktop is still visible. Wayland does
	// not expose a universal "window under pointer" API, so AT-SPI supplies
	// screen-space rectangles for the overlay's local hit-test.
	frames, listErr := grab.ListWindows(ctx)
	if listErr != nil {
		// Keep a non-nil empty slice so a failed metadata backend cannot make the
		// full monitor look like an already-selected window.
		frames = []grab.WindowFrame{}
		w.captureTrace.log("window", "window metadata unavailable: %v", listErr)
	} else {
		w.captureTrace.log("window", "window metadata frames=%d", len(frames))
	}

	// Hide Lamha before taking the monitor shot so the app window is never part
	// of its own capture. The normal screenshot path already handles the
	// compositor/portal fallback and restores the main window after the overlay.
	if w.captureWindowPlan.hideBeforeGrab {
		w.hideForCursorCapture()
	}
	w.captureTrace.log("window", "grab full monitor via silent Wayland screenshot")
	staging, err := w.grabSilent(ctx)
	if err != nil {
		w.captureFailed(err)
		return
	}
	if size, sizeErr := grab.PNGSize(staging); sizeErr == nil {
		w.captureTrace.log("window", "monitor frame saved staging=%s size=%dx%d", staging, size.X, size.Y)
	}

	glib.IdleAdd(func() {
		w.finishCaptureGrab()
		log.Printf("opening capture overlay")
		// The screenshot is a complete monitor. The overlay highlights the window
		// under the cursor and crops it on a single click.
		w.openCaptureOverlayOn(CaptureWindow, staging, frames, mon)
	})
}

// hideForCursorCapture uses a shorter settle period than the regular screen
// capture. The window list is collected before hiding, and 80 ms is enough for
// GNOME to commit the unmap while avoiding an unnecessary pause before the
// silent screenshot portal starts.
func (w *Window) hideForCursorCapture() {
	w.hideForCaptureSettled(80 * time.Millisecond)
}

func (w *Window) hideForCapture() {
	w.hideForCaptureSettled(200 * time.Millisecond)
}

func (w *Window) hideForCaptureSettled(settle time.Duration) {
	done := make(chan struct{})
	glib.IdleAdd(func() {
		w.parkTransientWindows()
		w.hidePortalHostLocked()
		w.window.SetVisible(false)
		close(done)
	})
	<-done
	time.Sleep(settle)
}

func (w *Window) grabSilent(ctx context.Context) (string, error) {
	if w.captureTrace != nil {
		w.captureTrace.log("grab", "try compositor")
	} else {
		log.Printf("trying silent compositor grab")
	}
	staging, err := grab.Fast(ctx)
	if err == nil && !grab.TooSmall(staging) {
		if w.captureTrace != nil {
			w.captureTrace.log("grab", "compositor ok")
		}
		return staging, nil
	}
	if err != nil {
		if w.captureTrace != nil {
			w.captureTrace.log("grab", "compositor failed: %v", err)
		} else {
			log.Printf("compositor grab unavailable, using desktop portal: %v", err)
		}
	} else {
		if w.captureTrace != nil {
			w.captureTrace.log("grab", "compositor too small")
		} else {
			log.Printf("compositor grab was too small; using desktop portal")
		}
		os.Remove(staging)
	}
	glib.IdleAdd(func() {
		w.status.SetText(i18n.T("Requesting screenshot access…"))
	})

	parent := ""
	if w.windowMapped() {
		if w.captureTrace != nil {
			w.captureTrace.log("grab", "export portal parent")
		}
		var drop func()
		parent, drop = w.exportPortalParent(ctx)
		defer drop()
	}
	if w.captureTrace != nil {
		w.captureTrace.log("grab", "silent portal parent=%q mapped=%v", parent, w.windowMapped())
	} else {
		log.Printf("portal parent=%q", parent)
	}

	staging, err = grab.ViaPortal(ctx, portal.ScreenshotOptions{ParentWindow: parent})
	if err == nil && !grab.TooSmall(staging) {
		if w.captureTrace != nil {
			w.captureTrace.log("grab", "silent portal ok")
		}
		return staging, nil
	}
	if err != nil && errors.Is(err, portal.ErrCancelled) {
		return "", err
	}
	if err == nil {
		log.Printf("silent portal grab was too small")
		os.Remove(staging)
		return "", errors.New("screenshot was empty")
	}
	if !errors.Is(err, portal.ErrDenied) {
		return "", err
	}

	if w.captureTrace != nil {
		w.captureTrace.log("grab", "silent portal failed: %v; asking interactively", err)
	} else {
		log.Printf("silent portal failed; asking GNOME for permission: %v", err)
	}
	glib.IdleAdd(func() {
		w.status.SetText(i18n.T("GNOME needs one-time permission. Allow the system screenshot dialog."))
	})
	// A dedicated transparent host supplies a real portal parent without
	// presenting the history window or including it in the screenshot.
	parent, drop := w.portalParent(ctx, true)
	defer drop()
	defer w.hidePortalHost()
	if w.captureTrace != nil {
		w.captureTrace.log("grab", "interactive portal parent=%q", parent)
	} else {
		log.Printf("portal parent=%q", parent)
	}
	staging, err = grab.ViaPortal(ctx, portal.ScreenshotOptions{
		ParentWindow: parent,
		Interactive:  true,
	})
	if err != nil {
		log.Printf("portal grab failed: %v", err)
		return "", err
	}
	if grab.TooSmall(staging) {
		os.Remove(staging)
		return "", errors.New("screenshot was empty")
	}
	return staging, nil
}

func (w *Window) hidePortalHost() {
	glib.IdleAdd(func() { w.hidePortalHostLocked() })
}

func (w *Window) hidePortalHostLocked() {
	if w.portalHost != nil {
		w.portalHost.SetVisible(false)
	}
}

func (w *Window) windowMapped() bool {
	ready := make(chan bool, 1)
	glib.IdleAdd(func() {
		ready <- w.window.Mapped() && w.window.Surface() != nil
	})
	select {
	case ok := <-ready:
		return ok
	case <-time.After(time.Second):
		return false
	}
}

func mapPickerFrames(frames []grab.WindowFrame, mon image.Rectangle) []pickerFrame {
	out := make([]pickerFrame, 0, len(frames))
	for _, frame := range frames {
		r := frame.Bounds
		if !mon.Empty() {
			r = r.Intersect(mon).Sub(mon.Min)
		}
		if r.Dx() >= 32 && r.Dy() >= 32 {
			out = append(out, pickerFrame{source: frame, bounds: r})
		}
	}
	return out
}

func pickerToScreen(r image.Rectangle, mon image.Rectangle) image.Rectangle {
	if mon.Empty() {
		return r
	}
	return r.Add(mon.Min)
}
