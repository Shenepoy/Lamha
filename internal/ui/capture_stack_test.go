package ui

import (
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/lamha-app/lamha/internal/annotate"
	"image"
	"testing"
)

func TestOnlyTopCaptureHandlesConfirmation(t *testing.T) {
	parent := &Window{}
	bottom := &captureOverlay{parent: parent, selection: image.Rect(10, 20, 100, 200), width: 12, tool: annotate.ToolText, staging: "existing.png", restoreMain: true}
	top := &captureOverlay{parent: parent}
	parent.pushOverlay(bottom)
	parent.pushOverlay(top)
	// A valid lower selection must not touch rendering, saving or dismissal.
	bottom.confirm()
	if bottom.handleKey(gdk.KEY_Return, 0) {
		t.Fatal("lower capture handled Enter")
	}
	if !top.handleKey(gdk.KEY_Return, 0) {
		t.Fatal("top capture did not consume Enter")
	}
	parent.removeOverlay(top)
	// Holding Enter when the next capture is revealed must not save that one.
	if !bottom.handleKey(gdk.KEY_Return, 0) {
		t.Fatal("held Enter was not consumed")
	}
	if bottom.fading || bottom.staging != "existing.png" || bottom.width != 12 || !bottom.restoreMain || bottom.selection != image.Rect(10, 20, 100, 200) {
		t.Fatal("another capture changed the lower screenshot")
	}
	if parent.overlay != bottom || len(parent.overlays) != 1 {
		t.Fatal("lower capture was not restored")
	}
}

func TestRemovingCapturePreservesOtherLayers(t *testing.T) {
	parent := &Window{}
	layers := []*captureOverlay{{parent: parent}, {parent: parent}, {parent: parent}}
	for _, layer := range layers {
		parent.pushOverlay(layer)
	}
	parent.removeOverlay(layers[1])
	if parent.overlay != layers[2] || len(parent.overlays) != 2 {
		t.Fatal("closing a middle capture disturbed the top")
	}
	parent.removeOverlay(layers[2])
	if parent.overlay != layers[0] {
		t.Fatal("closing top did not restore previous capture")
	}
	parent.removeOverlay(layers[0])
	if parent.overlay != nil || len(parent.overlays) != 0 {
		t.Fatal("capture stack did not empty")
	}
	for _, overlay := range parent.overlays[:cap(parent.overlays)] {
		if overlay != nil {
			t.Fatal("capture stack retained a closed overlay")
		}
	}
}

func TestNewCaptureStackClearsPreviousHeldAction(t *testing.T) {
	parent := &Window{captureActionHeld: true}
	first := &captureOverlay{parent: parent}
	parent.pushOverlay(first)
	if parent.captureActionHeld {
		t.Fatal("new capture inherited the previous Enter press")
	}
	parent.captureActionHeld = true
	parent.pushOverlay(&captureOverlay{parent: parent})
	if !parent.captureActionHeld {
		t.Fatal("stacked capture lost protection against held Enter")
	}
}

func TestEnterFinishesCaptureWhileTextIsActive(t *testing.T) {
	parent := &Window{}
	overlay := &captureOverlay{parent: parent}
	parent.overlay = overlay
	overlay.text.draft.active = true
	// An empty region safely skips saving, but the real key handler must still
	// consume confirmation rather than leaving Enter to only activate the entry.
	if !overlay.keyPressed(gdk.KEY_Return, 0) || !parent.captureActionHeld {
		t.Fatal("first Enter only edits text instead of confirming capture")
	}
}
