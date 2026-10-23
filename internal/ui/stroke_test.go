package ui

import "testing"

func TestStrokePreviewStaysFixed(t *testing.T) {
	thinW, thinH := strokePreviewSize(true, false)
	thickW, thickH := strokePreviewSize(true, false)
	if thinW != thickW || thinH != thickH {
		t.Fatalf("compact preview must not depend on stroke width: %d×%d vs %d×%d", thinW, thinH, thickW, thickH)
	}
	if thinW != compactPreviewLength || thinH != compactPreviewBreadth {
		t.Fatalf("compact horizontal preview = %d×%d", thinW, thinH)
	}
	vw, vh := strokePreviewSize(true, true)
	if vw != verticalPreviewSize || vh != verticalPreviewSize {
		t.Fatalf("compact vertical preview = %d×%d", vw, vh)
	}
	if vw > 32 || vh > 36 {
		t.Fatalf("vertical preview must not widen the toolbar: %d×%d", vw, vh)
	}
	ew, eh := strokePreviewSize(false, false)
	if ew != editorPreviewLength || eh != editorPreviewBreadth {
		t.Fatalf("editor preview = %d×%d", ew, eh)
	}
}

// Wheel notches and smooth touchpad movement should use the same bounds and
// direction, without losing small deltas or sticking after reaching an edge.
func TestStrokeWheel(t *testing.T) {
	var wheel strokeWheel
	width := 8.0
	for _, test := range []struct {
		delta float64
		want  float64
	}{
		{-1, 9}, {1, 8}, {-3, 11},
		{-0.4, 11}, {-0.4, 11}, {-0.4, 12},
		{1, 11}, // reverse immediately despite accumulated fractional motion
		{-100, 48}, {1, 47}, {100, 1}, {-1, 2},
	} {
		width = wheel.apply(width, test.delta)
		if width != test.want {
			t.Fatalf("scroll %v: width = %v, want %v", test.delta, width, test.want)
		}
	}
}
