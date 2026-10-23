package ui

import (
	"math"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/lamha-app/lamha/internal/annotate"
)

func toolCursorDiameter(tool annotate.Tool, width float64) float64 {
	switch tool {
	case annotate.ToolPen, annotate.ToolArrow, annotate.ToolBox, annotate.ToolEllipse:
		return math.Max(width, 1)
	case annotate.ToolMagicErase:
		return math.Max(width, 8)
	case annotate.ToolStep:
		return annotate.StepDiameter(width)
	default:
		return 0
	}
}

// Draw in widget coordinates so the outline remains readable at every zoom,
// while the enclosed diameter tracks the actual size in image pixels.
func drawToolCursor(cr *cairo.Context, tool annotate.Tool, width, scale, x, y float64) {
	diameter := toolCursorDiameter(tool, width)
	if diameter == 0 || scale <= 0 {
		return
	}
	radius := diameter * scale / 2
	cr.Save()
	cr.SetDash(nil, 0)
	cr.NewPath()
	cr.Arc(x, y, radius, 0, 2*math.Pi)
	cr.SetSourceRGBA(0, 0, 0, 0.85)
	cr.SetLineWidth(3)
	cr.StrokePreserve()
	cr.SetSourceRGBA(1, 1, 1, 0.95)
	cr.SetLineWidth(1)
	cr.Stroke()
	cr.Restore()
}
