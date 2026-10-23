package annotate

import (
	"image"
	"image/color"
	"math"

	"github.com/diamondburned/gotk4/pkg/cairo"
)

// PaintPenPath draws the same rounded, smoothed path for live and saved strokes.
// Paint once so repeated points and crossings do not build up extra coverage.
func PaintPenPath(cr *cairo.Context, points []Point, width float64) {
	if cr == nil || len(points) == 0 {
		return
	}
	appendPenPath(cr, points, width)
	if len(points) == 1 {
		cr.Fill()
	} else {
		cr.Stroke()
	}
}

func appendPenPath(cr *cairo.Context, points []Point, width float64) {
	width = math.Max(width, 1)
	cr.SetLineWidth(width)
	cr.SetLineCap(cairo.LineCapRound)
	cr.SetLineJoin(cairo.LineJoinRound)
	cr.NewPath()
	if len(points) == 1 {
		cr.Arc(points[0].X, points[0].Y, width/2, 0, 2*math.Pi)
		return
	}
	cr.MoveTo(points[0].X, points[0].Y)
	for i := 1; i < len(points)-1; i++ {
		midX := (points[i].X + points[i+1].X) / 2
		midY := (points[i].Y + points[i+1].Y) / 2
		cr.CurveTo(points[i].X, points[i].Y, points[i].X, points[i].Y, midX, midY)
	}
	last := points[len(points)-1]
	cr.LineTo(last.X, last.Y)
}

func hitPenPath(points []Point, width float64, p Point, slop float64) bool {
	if len(points) == 0 {
		return false
	}
	radius := math.Max(width/2, 4) + slop
	if len(points) == 1 {
		return math.Hypot(p.X-points[0].X, p.Y-points[0].Y) <= radius
	}
	surface := cairo.CreateImageSurface(cairo.FormatARGB32, 1, 1)
	defer surface.Close()
	cr := cairo.Create(surface)
	defer cr.Close()
	appendPenPath(cr, points, radius*2)
	return cr.InStroke(p.X, p.Y)
}

func drawPenPath(dst *image.NRGBA, points []Point, width float64, ink color.NRGBA) {
	if dst == nil || len(points) == 0 {
		return
	}
	minX, minY, maxX, maxY := points[0].X, points[0].Y, points[0].X, points[0].Y
	for _, p := range points[1:] {
		minX = math.Min(minX, p.X)
		minY = math.Min(minY, p.Y)
		maxX = math.Max(maxX, p.X)
		maxY = math.Max(maxY, p.Y)
	}
	pad := math.Max(width, 1)/2 + 2
	bounds := image.Rect(int(math.Floor(minX-pad)), int(math.Floor(minY-pad)), int(math.Ceil(maxX+pad)), int(math.Ceil(maxY+pad))).Intersect(dst.Bounds())
	if bounds.Empty() {
		return
	}
	surface := cairo.CreateImageSurface(cairo.FormatARGB32, bounds.Dx(), bounds.Dy())
	defer surface.Close()
	cr := cairo.Create(surface)
	defer cr.Close()
	cr.Translate(-float64(bounds.Min.X), -float64(bounds.Min.Y))
	cr.SetSourceRGBA(float64(ink.R)/255, float64(ink.G)/255, float64(ink.B)/255, float64(ink.A)/255)
	PaintPenPath(cr, points, width)
	blitCairoOver(dst, bounds.Min.X, bounds.Min.Y, surface)
}
