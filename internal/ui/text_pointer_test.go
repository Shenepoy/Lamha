package ui

import (
	"github.com/lamha-app/lamha/internal/annotate"
	"math"
	"testing"
)

func TestTextPointerClickAndDrag(t *testing.T) {
	doc := &annotate.Document{}
	doc.Add(annotate.Stroke{Tool: annotate.ToolText, Text: "عربي", Width: 8, X1: 100, Y1: 60})
	var pointer textPointer
	pointer.begin(doc, annotate.ToolText, annotate.Point{X: 110, Y: 80})
	if pointer.hit != 0 || pointer.update(1, 1) || pointer.dragged {
		t.Fatal("a click or slight hand movement must edit text")
	}
	if !pointer.update(12, 0) || !pointer.dragged {
		t.Fatal("held pointer movement must drag")
	}
	if !pointer.update(0, 0) {
		t.Fatal("returning to the start must not turn drag into a click")
	}
	pointer.begin(doc, annotate.ToolText, annotate.Point{X: 300, Y: 300})
	if pointer.hit != -1 || pointer.dragged || pointer.update(30, 10) {
		t.Fatal("blank canvas is not an existing label")
	}
}

func TestTextRestyleKeepsCenter(t *testing.T) {
	stroke := annotate.Stroke{Tool: annotate.ToolText, Text: "العربي English", Width: 8, X1: 100, Y1: 60}
	center := stroke.X1 + annotate.MeasureText(stroke.Text, stroke.Width).Width/2
	resized := strokeWithWidth(stroke, 16)
	if math.Abs(resized.X1+annotate.MeasureText(resized.Text, resized.Width).Width/2-center) > 0.01 || resized.Y1 != stroke.Y1 {
		t.Fatal("changing size moved text center")
	}
}
