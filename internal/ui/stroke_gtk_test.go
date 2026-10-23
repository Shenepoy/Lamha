package ui

import (
	"os"
	"runtime"
	"testing"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

func TestUnifiedStrokeControl(t *testing.T) {
	if os.Getenv("LAMHA_TEST_STROKE") != "1" {
		t.Skip("requires an isolated GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	ensureTypography()
	ensureToolbarCSS()
	window := gtk.NewWindow()
	defer window.Destroy()
	width, changes := 8.0, 0
	var control *strokeControl
	setWidth := func(next float64) {
		width = clampStroke(next)
		changes++
		control.SetValue(width)
	}
	control = newStrokeControl(width, true, true, strokeWidthTip(), setWidth)
	window.SetChild(control.box)
	if control.box.FirstChild() == nil || control.button.NextSibling() != nil {
		t.Fatal("thickness must have one visible toolbar control")
	}
	controller := bindStrokeScroll(&window.Widget, func() float64 { return width }, setWidth)
	if controller.PropagationPhase() != gtk.PhaseCapture || controller.PropagationLimit() != gtk.LimitNone {
		t.Fatal("wheel must reach the window before the canvas and toolbar")
	}
	control.adjustment.SetValue(9)
	if width != 9 || control.value.Text() != "9" || control.adjustment.Value() != 9 || changes != 1 {
		t.Fatalf("adjustment did not update the unified control once: width=%v label=%s changes=%d", width, control.value.Text(), changes)
	}
	// The popover slider, wheel, and programmatic selection changes share the
	// adjustment; updating the label must never recursively edit the document.
	control.adjustment.SetValue(15)
	if width != 15 || control.value.Text() != "15" || changes != 2 {
		t.Fatal("slider did not synchronize width")
	}
	control.SetValue(25)
	if control.value.Text() != "25" || changes != 2 {
		t.Fatal("selection update triggered an extra document edit")
	}
	control.SetVertical(true)
	if control.content.Orientation() != gtk.OrientationVertical {
		t.Fatal("unified control did not adapt to vertical toolbar")
	}
	control.SetDark(false)
}
