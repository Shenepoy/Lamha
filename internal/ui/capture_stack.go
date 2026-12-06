package ui

import (
	"slices"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/lamha-app/lamha/internal/keys"
)

func (o *captureOverlay) isTop() bool {
	return o.parent == nil || o.parent.overlay == o
}

func (o *captureOverlay) setInputEnabled(enabled bool) {
	phase := gtk.PhaseNone
	if enabled {
		phase = gtk.PhaseCapture
	}
	if o.keysCtl != nil {
		o.keysCtl.SetPropagationPhase(phase)
	}
	if o.scrollCtl != nil {
		o.scrollCtl.SetPropagationPhase(phase)
	}
	if o.host != nil {
		o.host.SetCanTarget(enabled)
	}
	if !enabled {
		if o.stroke != nil && o.stroke.button != nil {
			o.stroke.button.Popdown()
		}
		o.hideStepPop()
	}
	if o.window != nil && !enabled {
		o.window.SetFocus(nil)
	}
	if enabled {
		if o.text.active() && o.text.entry != nil {
			o.text.entry.GrabFocus()
		} else if o.canvas != nil {
			o.canvas.GrabFocus()
		}
	}
}

func (w *Window) pushOverlay(overlay *captureOverlay) {
	if w.overlay != nil {
		w.overlay.setInputEnabled(false)
	} else {
		// The previous overlay may have closed on key-down and removed its
		// controller before key-up. A new stack must not inherit that latch.
		w.captureActionHeld = false
	}
	w.overlays = append(w.overlays, overlay)
	w.overlay = overlay
	overlay.setInputEnabled(true)
}

func (w *Window) removeOverlay(overlay *captureOverlay) {
	for i, candidate := range w.overlays {
		if candidate == overlay {
			w.overlays = slices.Delete(w.overlays, i, i+1)
			break
		}
	}
	w.overlay = nil
	if len(w.overlays) > 0 {
		w.overlay = w.overlays[len(w.overlays)-1]
		w.overlay.setInputEnabled(true)
	}
}

// A held Enter/Escape must not cascade into the capture revealed underneath.
func (o *captureOverlay) handleKey(keyval uint, state gdk.ModifierType) bool {
	if !o.isTop() {
		return false
	}
	for _, binding := range []keys.ID{keys.Confirm, keys.Save, keys.Escape} {
		if matchAccel(keys.Current().Accel(binding), keyval, state) {
			if o.parent != nil {
				if o.parent.captureActionHeld {
					return true
				}
				o.parent.captureActionHeld = true
			}
			break
		}
	}
	return handleAnnotateKey(keyval, state, o.keyActions())
}
