package annotate

import (
	"image"
	"image/color"
	"math"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/diamondburned/gotk4/pkg/pango"
	"github.com/diamondburned/gotk4/pkg/pangocairo"
	"github.com/lamha-app/lamha/internal/typography"
)

const textFontFamily = typography.Family

func newTextLayout(cr *cairo.Context, text string, size float64) *pango.Layout {
	typography.Ensure()
	layout := pangocairo.CreateLayout(cr)
	typography.ConfigureAnnotationLayout(layout)
	layout.SetAutoDir(true)
	desc := pango.NewFontDescription()
	desc.SetFamily(textFontFamily)
	desc.SetAbsoluteSize(math.Max(10, size) * pango.SCALE)
	desc.SetWeight(pango.WeightBold)
	layout.SetFontDescription(desc)
	layout.SetText(text)
	return layout
}

// TextMetrics describes the logical line box in image pixels.
type TextMetrics struct{ Width, Height, Baseline float64 }

func MeasureText(text string, width float64) TextMetrics {
	surface := cairo.CreateImageSurface(cairo.FormatARGB32, 1, 1)
	layout := newTextLayout(cairo.Create(surface), text, TextSize(width))
	w, h := layout.Size()
	return TextMetrics{Width: float64(w) / pango.SCALE, Height: float64(h) / pango.SCALE, Baseline: float64(layout.Baseline()) / pango.SCALE}
}

// TextStartCursor is the starting caret position relative to the annotation
// origin. Editors use it to align native bidi input with the saved renderer.
func TextStartCursor(text string, width float64) Point {
	surface := cairo.CreateImageSurface(cairo.FormatARGB32, 1, 1)
	cr := cairo.Create(surface)
	cursor, _ := newTextLayout(cr, text, TextSize(width)).CursorPos(0)
	return Point{X: float64(cursor.X()) / pango.SCALE, Y: float64(cursor.Y()) / pango.SCALE}
}

func measurePangoText(text string, width float64) (w, h int, ok bool) {
	bounds, ok := measurePangoTextBounds(text, width)
	return bounds.Dx(), bounds.Dy(), ok
}

func measurePangoTextBounds(text string, width float64) (image.Rectangle, bool) {
	if text == "" {
		text = " "
	}
	surf := cairo.CreateImageSurface(cairo.FormatARGB32, 1, 1)
	if surf == nil {
		return image.Rectangle{}, false
	}
	cr := cairo.Create(surf)
	if cr == nil {
		return image.Rectangle{}, false
	}
	ink, logical := newTextLayout(cr, text, TextSize(width)).PixelExtents()
	if ink == nil || logical == nil {
		return image.Rectangle{}, false
	}
	// Combining marks and Arabic diacritics may extend beyond the logical
	// line box, including above the origin. Keep those pixels in saved text.
	bounds := image.Rect(logical.X(), logical.Y(), logical.X()+logical.Width(), logical.Y()+logical.Height())
	bounds = bounds.Union(image.Rect(ink.X(), ink.Y(), ink.X()+ink.Width(), ink.Y()+ink.Height()))
	return bounds, !bounds.Empty()
}

func pangoTextBounds(x, y float64, text string, width float64) (image.Rectangle, bool) {
	bounds, ok := measurePangoTextBounds(text, width)
	if !ok {
		return image.Rectangle{}, false
	}
	pad := math.Max(3, TextSize(width)*0.12)
	return RectFromPoints(x+float64(bounds.Min.X)-pad, y+float64(bounds.Min.Y)-pad, x+float64(bounds.Max.X)+pad, y+float64(bounds.Max.Y)+pad), true
}

// PaintText draws shaped Unicode, including Arabic, into a cairo context.
// Preview and saved text use the same raster, including glyph overhangs.
func PaintText(cr *cairo.Context, x, y float64, text string, r, g, b float64, width float64) {
	if text == "" || cr == nil {
		return
	}
	ink := color.NRGBA{R: uint8(math.Round(r * 255)), G: uint8(math.Round(g * 255)), B: uint8(math.Round(b * 255)), A: 255}
	surface, offset, ok := pangoTextSurface(text, ink, width)
	if !ok {
		return
	}
	cr.Save()
	cr.SetSourceSurface(surface, x+float64(offset.X), y+float64(offset.Y))
	cr.Paint()
	cr.Restore()
}

func drawPangoLabel(dst *image.NRGBA, x, y float64, text string, ink color.NRGBA, width float64) bool {
	if text == "" || dst == nil {
		return false
	}
	surface, offset, ok := pangoTextSurface(text, ink, width)
	if !ok {
		return false
	}
	blitCairoOver(dst, int(math.Round(x))+offset.X, int(math.Round(y))+offset.Y, surface)
	return true
}

func pangoTextSurface(text string, ink color.NRGBA, width float64) (*cairo.Surface, image.Point, bool) {
	bounds, ok := measurePangoTextBounds(text, width)
	if !ok {
		return nil, image.Point{}, false
	}
	pad := 4
	surface := cairo.CreateImageSurface(cairo.FormatARGB32, bounds.Dx()+pad*2, bounds.Dy()+pad*2)
	if surface == nil {
		return nil, image.Point{}, false
	}
	cr := cairo.Create(surface)
	if cr == nil {
		return nil, image.Point{}, false
	}
	cr.SetSourceRGBA(float64(ink.R)/255, float64(ink.G)/255, float64(ink.B)/255, float64(ink.A)/255)
	cr.MoveTo(float64(pad-bounds.Min.X), float64(pad-bounds.Min.Y))
	pangocairo.ShowLayout(cr, newTextLayout(cr, text, TextSize(width)))
	return surface, bounds.Min.Sub(image.Pt(pad, pad)), true
}

func blitCairoOver(dst *image.NRGBA, ox, oy int, surf *cairo.Surface) {
	if dst == nil || surf == nil {
		return
	}
	surf.Flush()
	data := surf.Data()
	stride := surf.Stride()
	w, h := surf.Width(), surf.Height()
	bounds := dst.Bounds()
	for row := 0; row < h; row++ {
		dy := oy + row
		if dy < bounds.Min.Y || dy >= bounds.Max.Y {
			continue
		}
		off := row * stride
		if off < 0 || off >= len(data) {
			continue
		}
		line := data[off:]
		for col := 0; col < w; col++ {
			dx := ox + col
			if dx < bounds.Min.X || dx >= bounds.Max.X {
				continue
			}
			i := col * 4
			if i+3 >= len(line) {
				break
			}
			b, g, r, a := line[i], line[i+1], line[i+2], line[i+3]
			if a == 0 {
				continue
			}
			if a < 255 {
				ia := int(a)
				r = uint8((int(r)*255 + ia/2) / ia)
				g = uint8((int(g)*255 + ia/2) / ia)
				b = uint8((int(b)*255 + ia/2) / ia)
			}
			dst.SetNRGBA(dx, dy, overNRGBA(dst.NRGBAAt(dx, dy), color.NRGBA{R: r, G: g, B: b, A: a}))
		}
	}
}

func overNRGBA(dst, src color.NRGBA) color.NRGBA {
	if src.A == 255 || dst.A == 0 {
		return src
	}
	if src.A == 0 {
		return dst
	}
	sa := uint32(src.A)
	inv := 255 - sa
	return color.NRGBA{
		R: uint8((uint32(src.R)*sa + uint32(dst.R)*inv) / 255),
		G: uint8((uint32(src.G)*sa + uint32(dst.G)*inv) / 255),
		B: uint8((uint32(src.B)*sa + uint32(dst.B)*inv) / 255),
		A: uint8(sa + uint32(dst.A)*inv/255),
	}
}
