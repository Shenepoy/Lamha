package ui

import (
	"fmt"
	"math"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/i18n"
	"github.com/lamha-app/lamha/internal/keys"
)

const (
	minStrokeWidth = 1
	maxStrokeWidth = 48

	compactPreviewLength  = 36
	compactPreviewBreadth = 36
	verticalPreviewSize   = 32
	editorPreviewLength   = 64
	editorPreviewBreadth  = 18
	strokePreviewPad      = 3.0
)

type strokeControl struct {
	box        *gtk.Box
	button     *gtk.MenuButton
	content    *gtk.Box
	preview    *gtk.DrawingArea
	adjustment *gtk.Adjustment
	value      *gtk.Label
	updating   bool
	compact    bool
	dark       bool
	vertical   bool
}

func strokeWidthTip() string {
	return withKey(i18n.T("Stroke width"), keys.WidthDown) + " / " + accelLabel(keys.Current().Accel(keys.WidthUp)) + " · " + i18n.T("Scroll anywhere to adjust")
}

func clampStroke(width float64) float64 {
	width = math.Round(width)
	if width < minStrokeWidth {
		return minStrokeWidth
	}
	if width > maxStrokeWidth {
		return maxStrokeWidth
	}
	return width
}

func newStrokeControl(value float64, compact, dark bool, tooltip string, onChange func(float64)) *strokeControl {
	value = clampStroke(value)
	adj := gtk.NewAdjustment(value, minStrokeWidth, maxStrokeWidth, 1, 4, 0)

	box := gtk.NewBox(gtk.OrientationHorizontal, 0)
	box.SetVAlign(gtk.AlignCenter)
	box.SetHAlign(gtk.AlignCenter)
	ctrl := &strokeControl{box: box, adjustment: adj, compact: compact, dark: dark}

	// One toolbar control combines the live preview and numeric size. The
	// precise slider stays in a popover rather than occupying the toolbar.
	button := gtk.NewMenuButton()
	button.AddCSSClass("lamha-stroke-control")
	button.SetTooltipText(fmt.Sprintf("%s: %.0f px\n%s", i18n.T("Stroke width"), value, tooltip))
	unfocusable(&button.Widget)
	content := gtk.NewBox(gtk.OrientationHorizontal, 6)
	content.SetDirection(gtk.TextDirLTR)
	preview := gtk.NewDrawingArea()
	preview.SetHAlign(gtk.AlignCenter)
	preview.SetVAlign(gtk.AlignCenter)
	preview.AddCSSClass("lamha-stroke-preview")
	preview.SetDrawFunc(func(_ *gtk.DrawingArea, cr *cairo.Context, width, height int) {
		drawStrokePreview(cr, width, height, adj.Value(), ctrl.dark, ctrl.vertical)
	})
	valueLabel := gtk.NewLabel(fmt.Sprintf("%.0f", value))
	valueLabel.SetWidthChars(2)
	valueLabel.AddCSSClass("lamha-stroke-value")
	content.Append(preview)
	content.Append(valueLabel)
	button.SetChild(content)
	box.Append(button)

	popover := gtk.NewPopover()
	panel := gtk.NewBox(gtk.OrientationVertical, 8)
	panel.SetMarginTop(12)
	panel.SetMarginBottom(12)
	panel.SetMarginStart(12)
	panel.SetMarginEnd(12)
	panel.Append(gtk.NewLabel(i18n.T("Stroke width")))
	scale := gtk.NewScale(gtk.OrientationHorizontal, adj)
	scale.SetSizeRequest(200, -1)
	scale.SetDrawValue(true)
	scale.SetDigits(0)
	panel.Append(scale)
	popover.SetChild(panel)
	button.SetPopover(popover)

	ctrl.button = button
	ctrl.content = content
	ctrl.preview = preview
	ctrl.value = valueLabel
	ctrl.SetDark(dark)
	ctrl.applyLayout()
	adj.ConnectValueChanged(func() {
		ctrl.value.SetText(fmt.Sprintf("%.0f", adj.Value()))
		ctrl.button.SetTooltipText(fmt.Sprintf("%s: %.0f px\n%s", i18n.T("Stroke width"), adj.Value(), tooltip))
		preview.QueueDraw()
		if ctrl.updating {
			return
		}
		onChange(adj.Value())
	})
	return ctrl
}

func (s *strokeControl) SetVertical(vertical bool) {
	if s == nil {
		return
	}
	s.vertical = vertical
	s.applyLayout()
}

func (s *strokeControl) applyLayout() {
	if s == nil || s.preview == nil {
		return
	}
	width, height := strokePreviewSize(s.compact, s.vertical)
	s.preview.SetSizeRequest(width, height)
	s.preview.SetContentWidth(width)
	s.preview.SetContentHeight(height)
	s.preview.QueueDraw()
	if s.vertical {
		s.content.SetOrientation(gtk.OrientationVertical)
		s.content.SetSpacing(0)
	} else {
		s.content.SetOrientation(gtk.OrientationHorizontal)
		s.content.SetSpacing(4)
	}
}

func (s *strokeControl) SetDark(dark bool) {
	if s == nil || s.button == nil {
		return
	}
	s.dark = dark
	s.button.RemoveCSSClass("lamha-stroke-control-dark")
	if dark {
		s.button.AddCSSClass("lamha-stroke-control-dark")
	}
	s.preview.QueueDraw()
}

// Capture scroll before child widgets so the canvas, toolbar, and text entry
// all adjust thickness once, without also scrolling a slider or toolbar.
func bindStrokeScroll(widget *gtk.Widget, getWidth func() float64, setWidth func(float64)) *gtk.EventControllerScroll {
	controller := gtk.NewEventControllerScroll(gtk.EventControllerScrollVertical)
	controller.SetPropagationPhase(gtk.PhaseCapture)
	controller.SetPropagationLimit(gtk.LimitNone)
	var wheel strokeWheel
	controller.ConnectScrollBegin(func() { wheel.remainder = 0 })
	controller.ConnectScroll(func(_, dy float64) bool {
		width := getWidth()
		if next := wheel.apply(width, dy); next != width {
			setWidth(next)
		}
		return true
	})
	widget.AddController(controller)
	return controller
}

type strokeWheel struct{ remainder float64 }

func (w *strokeWheel) apply(width, dy float64) float64 {
	if math.IsNaN(dy) || math.IsInf(dy, 0) {
		return width
	}
	// Reversing direction should respond immediately, even after a partial
	// touchpad movement. Wheel-up increases; wheel-down decreases.
	delta := -dy
	if delta*w.remainder < 0 {
		w.remainder = 0
	}
	w.remainder += delta
	steps := math.Trunc(w.remainder)
	w.remainder -= steps
	next := clampStroke(width + steps)
	if next == minStrokeWidth || next == maxStrokeWidth {
		w.remainder = 0
	}
	return next
}

func (s *strokeControl) SetValue(width float64) {
	if s == nil {
		return
	}
	width = clampStroke(width)
	if s.adjustment.Value() == width {
		return
	}
	s.updating = true
	s.adjustment.SetValue(width)
	s.updating = false
}

func unfocusable(w *gtk.Widget) {
	w.SetFocusable(false)
	w.SetFocusOnClick(false)
}

func strokePreviewSize(compact, vertical bool) (width, height int) {
	if !compact {
		return editorPreviewLength, editorPreviewBreadth
	}
	if vertical {
		return verticalPreviewSize, verticalPreviewSize
	}
	return compactPreviewLength, compactPreviewBreadth
}

func drawStrokePreview(cr *cairo.Context, width, height int, thickness float64, dark, vertical bool) {
	line := clampStroke(thickness)
	if line < 1 {
		line = 1
	}
	room := math.Min(float64(width), float64(height)) - strokePreviewPad*2
	if room < 1 {
		room = 1
	}
	if line > room {
		line = room
	}
	if dark {
		cr.SetSourceRGB(1, 1, 1)
	} else {
		cr.SetSourceRGB(0.17, 0.18, 0.20)
	}
	cr.SetLineCap(cairo.LineCapRound)
	cr.SetLineWidth(line)
	if vertical {
		x := float64(width) / 2
		cr.MoveTo(x, strokePreviewPad)
		cr.LineTo(x, float64(height)-strokePreviewPad)
	} else {
		y := float64(height) / 2
		cr.MoveTo(strokePreviewPad, y)
		cr.LineTo(float64(width)-strokePreviewPad, y)
	}
	cr.Stroke()
}

func strokeWithWidth(stroke annotate.Stroke, width float64) annotate.Stroke {
	if stroke.Tool == annotate.ToolText {
		center := stroke.X1 + annotate.MeasureText(stroke.Text, stroke.Width).Width/2
		stroke.X1 = center - annotate.MeasureText(stroke.Text, width).Width/2
	}
	stroke.Width = width
	return stroke
}
