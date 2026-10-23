package annotate

import (
	"image"
	"image/color"
	"testing"
)

func TestArrowHasSharpTip(t *testing.T) {
	for _, width := range []float64{3, 16, 40} {
		dst := image.NewNRGBA(image.Rect(0, 0, 260, 180))
		strokeArrow(dst, 30, 90, 210, 90, width, color.NRGBA{R: 255, A: 255})
		if dst.NRGBAAt(211, 90).A != 0 {
			t.Errorf("width %v: rounded shaft protrudes beyond arrow tip", width)
		}
		if dst.NRGBAAt(100, 90).A == 0 || dst.NRGBAAt(205, 90).A == 0 {
			t.Errorf("width %v: arrow shaft or head missing", width)
		}
	}
}

func TestShortArrowStaysWithinLength(t *testing.T) {
	dst := image.NewNRGBA(image.Rect(0, 0, 200, 180))
	strokeArrow(dst, 80, 90, 110, 90, 40, color.NRGBA{R: 255, A: 255})
	if dst.NRGBAAt(40, 90).A != 0 || dst.NRGBAAt(115, 90).A != 0 {
		t.Fatal("short arrow spills beyond its endpoints")
	}
	if hitArrow(Stroke{X1: 80, Y1: 90, X2: 110, Y2: 90, Width: 40}, Point{X: 40, Y: 90}, 0) {
		t.Fatal("short arrow hit area includes oversized invisible head")
	}
}
