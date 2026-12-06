package ui

/*
#cgo pkg-config: cairo
#include <cairo.h>
#include <stdint.h>

static void paint_surface(uintptr_t context, uintptr_t surface, cairo_filter_t filter) {
	cairo_t *cr = (cairo_t *)context;
	cairo_set_source_surface(cr, (cairo_surface_t *)surface, 0, 0);
	cairo_pattern_set_filter(cairo_get_source(cr), filter);
	cairo_paint(cr);
}
*/
import "C"

import (
	"image"
	"runtime"

	"github.com/diamondburned/gotk4/pkg/cairo"
)

func imageSurface(img *image.NRGBA) *cairo.Surface {
	if img == nil {
		return nil
	}
	width, height := img.Rect.Dx(), img.Rect.Dy()
	if width < 1 || height < 1 {
		return nil
	}
	surf := cairo.CreateImageSurface(cairo.FormatARGB32, width, height)
	dst := surf.Data()
	src := img.Pix
	srcStride := img.Stride
	dstStride := surf.Stride()
	for y := 0; y < height; y++ {
		srow := src[y*srcStride:]
		drow := dst[y*dstStride:]
		for x := 0; x < width; x++ {
			si := x * 4
			di := x * 4
			a := srow[si+3]
			if a == 255 {
				drow[di+0] = srow[si+2]
				drow[di+1] = srow[si+1]
				drow[di+2] = srow[si+0]
				drow[di+3] = 255
				continue
			}
			if a == 0 {
				drow[di+0] = 0
				drow[di+1] = 0
				drow[di+2] = 0
				drow[di+3] = 0
				continue
			}
			ia := uint16(a)
			drow[di+0] = uint8(uint16(srow[si+2]) * ia / 255)
			drow[di+1] = uint8(uint16(srow[si+1]) * ia / 255)
			drow[di+2] = uint8(uint16(srow[si+0]) * ia / 255)
			drow[di+3] = a
		}
	}
	surf.MarkDirty()
	return surf
}

func paintSurface(cr *cairo.Context, surface *cairo.Surface, filter cairo.Filter) {
	if surface == nil {
		return
	}
	// The context owns its source pattern. Avoid taking an extra reference
	// that would keep the pixel surface alive until a Go finalizer ran.
	C.paint_surface(C.uintptr_t(cr.Native()), C.uintptr_t(surface.Native()), C.cairo_filter_t(filter))
	runtime.KeepAlive(cr)
	runtime.KeepAlive(surface)
}

func replaceImageSurface(surface **cairo.Surface, pixels *image.NRGBA) {
	if *surface != nil {
		(*surface).Close()
	}
	*surface = imageSurface(pixels)
}
