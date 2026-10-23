package annotate

import (
	"image"
	"image/color"
	"math"

	"github.com/diamondburned/gotk4/pkg/cairo"
)

// PaintArrow fills one outline so its shaft and head have the same crisp edge,
// with no soft brush stamps or compositing seam between them.
func PaintArrow(cr *cairo.Context, x1, y1, x2, y2, width float64) {
	if cr == nil || math.Hypot(x2-x1, y2-y1) < 0.001 {
		return
	}
	base, left, right, shaftWidth := ArrowGeometry(x1, y1, x2, y2, width)
	angle := math.Atan2(y2-y1, x2-x1)
	nx, ny := -math.Sin(angle)*shaftWidth/2, math.Cos(angle)*shaftWidth/2
	cr.NewPath()
	cr.MoveTo(x1+nx, y1+ny)
	cr.LineTo(base.X+nx, base.Y+ny)
	cr.LineTo(left.X, left.Y)
	cr.LineTo(x2, y2)
	cr.LineTo(right.X, right.Y)
	cr.LineTo(base.X-nx, base.Y-ny)
	cr.LineTo(x1-nx, y1-ny)
	cr.ArcNegative(x1, y1, shaftWidth/2, angle-math.Pi/2, angle-3*math.Pi/2)
	cr.ClosePath()
	cr.Fill()
}

func strokeArrow(dst *image.NRGBA, x1, y1, x2, y2, width float64, ink color.NRGBA) {
	if dst == nil || math.Hypot(x2-x1, y2-y1) < 0.001 {
		return
	}
	_, left, right, shaftWidth := ArrowGeometry(x1, y1, x2, y2, width)
	radius := shaftWidth / 2
	minX := math.Min(x1-radius, math.Min(x2, math.Min(left.X, right.X)))
	minY := math.Min(y1-radius, math.Min(y2, math.Min(left.Y, right.Y)))
	maxX := math.Max(x1+radius, math.Max(x2, math.Max(left.X, right.X)))
	maxY := math.Max(y1+radius, math.Max(y2, math.Max(left.Y, right.Y)))
	bounds := image.Rect(int(math.Floor(minX))-2, int(math.Floor(minY))-2, int(math.Ceil(maxX))+2, int(math.Ceil(maxY))+2).Intersect(dst.Bounds())
	if bounds.Empty() {
		return
	}
	surface := cairo.CreateImageSurface(cairo.FormatARGB32, bounds.Dx(), bounds.Dy())
	defer surface.Close()
	cr := cairo.Create(surface)
	defer cr.Close()
	cr.Translate(-float64(bounds.Min.X), -float64(bounds.Min.Y))
	cr.SetSourceRGBA(float64(ink.R)/255, float64(ink.G)/255, float64(ink.B)/255, float64(ink.A)/255)
	PaintArrow(cr, x1, y1, x2, y2, width)
	blitCairoOver(dst, bounds.Min.X, bounds.Min.Y, surface)
}
