package ui

import (
	"github.com/lamha-app/lamha/internal/annotate"
	"math"
)

// A click edits text; movement beyond the pointer threshold moves the label.
// Keep this decision until the next press so GTK signal ordering cannot turn
// a completed drag into an edit on mouse release.
type textPointer struct {
	hit     int
	dragged bool
}

func (p *textPointer) begin(doc *annotate.Document, tool annotate.Tool, point annotate.Point) {
	p.hit, p.dragged = -1, false
	if tool != annotate.ToolText {
		return
	}
	hit := textAt(doc, point)
	if stroke, ok := doc.Stroke(hit); ok && stroke.Tool == annotate.ToolText {
		p.hit = hit
	}
}

func (p *textPointer) update(dx, dy float64) bool {
	if p.hit < 0 {
		return false
	}
	if math.Hypot(dx, dy) >= 4 {
		p.dragged = true
	}
	return p.dragged
}

func textAt(doc *annotate.Document, point annotate.Point) int {
	for i := doc.Len() - 1; i >= 0; i-- {
		if stroke, ok := doc.Stroke(i); ok && stroke.Tool == annotate.ToolText && stroke.Hit(point, 6) {
			return i
		}
	}
	return -1
}
