package annotate

import (
	"image"
	"image/color"
	"math"
)

// ArrowGeometry returns the head base and corners plus the shaft width.
// Rendering, live previews and picking share the same bounded shape.
func ArrowGeometry(x1, y1, x2, y2, width float64) (base, left, right Point, shaftWidth float64) {
	dx, dy := x2-x1, y2-y1
	length := math.Hypot(dx, dy)
	if length < 0.001 {
		return Point{X: x1, Y: y1}, Point{X: x2, Y: y2}, Point{X: x2, Y: y2}, 1
	}
	shaftWidth = math.Min(math.Max(width, 1), length*0.35)
	headLength := math.Min(math.Max(shaftWidth*3, 12), length*0.65)
	ux, uy := dx/length, dy/length
	base = Point{X: x2 - ux*headLength, Y: y2 - uy*headLength}
	halfHead := headLength * 0.5
	left = Point{X: base.X - uy*halfHead, Y: base.Y + ux*halfHead}
	right = Point{X: base.X + uy*halfHead, Y: base.Y - ux*halfHead}
	return
}

func strokeEllipse(dst *image.NRGBA, x1, y1, x2, y2, width float64, ink color.NRGBA) {
	cx := (x1 + x2) / 2
	cy := (y1 + y2) / 2
	rx := math.Abs(x2-x1) / 2
	ry := math.Abs(y2-y1) / 2
	if rx < 1 {
		rx = 1
	}
	if ry < 1 {
		ry = 1
	}
	radius := math.Max(width/2, 0.8)
	steps := int(math.Ceil(2 * math.Pi * math.Max(rx, ry)))
	if steps < 24 {
		steps = 24
	}
	for i := 0; i < steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		stampDisc(dst, cx+rx*math.Cos(a), cy+ry*math.Sin(a), radius, ink)
	}
}

func pointInTriangle(p, a, b, c Point) bool {
	d1 := sign(p, a, b)
	d2 := sign(p, b, c)
	d3 := sign(p, c, a)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func sign(p, a, b Point) float64 {
	return (p.X-b.X)*(a.Y-b.Y) - (a.X-b.X)*(p.Y-b.Y)
}

func hitArrow(s Stroke, p Point, slop float64) bool {
	if math.Hypot(s.X2-s.X1, s.Y2-s.Y1) < 0.001 {
		return false
	}
	base, left, right, width := ArrowGeometry(s.X1, s.Y1, s.X2, s.Y2, s.Width)
	radius := math.Max(width/2, 4) + slop
	if distToSegment(p, Point{X: s.X1, Y: s.Y1}, base) <= radius {
		return true
	}
	tip := Point{X: s.X2, Y: s.Y2}
	if pointInTriangle(p, tip, left, right) {
		return true
	}
	for _, edge := range [][2]Point{{tip, left}, {left, right}, {right, tip}} {
		if distToSegment(p, edge[0], edge[1]) <= slop {
			return true
		}
	}
	return false
}

func hitEllipse(s Stroke, p Point, slop float64) bool {
	cx := (s.X1 + s.X2) / 2
	cy := (s.Y1 + s.Y2) / 2
	rx := math.Abs(s.X2-s.X1)/2 + slop
	ry := math.Abs(s.Y2-s.Y1)/2 + slop
	if rx < 1 || ry < 1 {
		return math.Hypot(p.X-cx, p.Y-cy) <= slop+4
	}
	nx := (p.X - cx) / rx
	ny := (p.Y - cy) / ry
	return nx*nx+ny*ny <= 1
}
