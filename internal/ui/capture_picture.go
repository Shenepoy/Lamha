package ui

import (
	"context"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"strings"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gdkpixbuf/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/lamha-app/lamha/internal/i18n"
)

const (
	captureThumbnailWidth  = 160
	captureThumbnailHeight = 100
)

// Limit concurrent thumbnail decodes without making the selected preview wait
// behind every thumbnail in a large history.
var (
	captureThumbnailSlots = make(chan struct{}, 2)
	capturePreviewSlots   = make(chan struct{}, 1)
)

// loadCapturePicture keeps thumbnails small and supplies codecs GTK may lack.
// The caller cancels work on the GTK thread before replacing the picture.
func loadCapturePicture(picture *gtk.Picture, path string, thumbnail bool) func() {
	picture.SetTooltipText("")
	extension := strings.ToLower(filepath.Ext(path))
	useGoDecoder := extension == ".jxl" || extension == ".avif"
	if !thumbnail && !useGoDecoder {
		picture.SetFilename(path)
		return func() {}
	}
	picture.SetPaintable(nil)
	slots := capturePreviewSlots
	if thumbnail {
		slots = captureThumbnailSlots
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		if ctx.Err() != nil {
			<-slots
			return
		}
		pixbuf, err := capturePicturePixbuf(path, thumbnail, useGoDecoder)
		if ctx.Err() != nil {
			<-slots
			return
		}
		coreglib.IdleAdd(func() {
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				picture.SetTooltipText(i18n.Tf("Could not load image: %v", err))
				return
			}
			picture.SetPaintable(gdk.NewTextureForPixbuf(pixbuf))
		})
	}()
	return func() {
		cancel()
		if thumbnail {
			picture.SetPaintable(nil)
		}
	}
}

func capturePicturePixbuf(path string, thumbnail, useGoDecoder bool) (*gdkpixbuf.Pixbuf, error) {
	if !useGoDecoder {
		return gdkpixbuf.NewPixbufFromFileAtScale(path, captureThumbnailWidth, captureThumbnailHeight, true)
	}
	pixels, err := decodeCapturePixels(path)
	if err != nil {
		return nil, err
	}
	width, height := pixels.Rect.Dx(), pixels.Rect.Dy()
	pixbuf := gdkpixbuf.NewPixbufFromBytes(glib.NewBytes(pixels.Pix), gdkpixbuf.ColorspaceRGB, true, 8, width, height, pixels.Stride)
	if !thumbnail || (width <= captureThumbnailWidth && height <= captureThumbnailHeight) {
		return pixbuf, nil
	}
	cropWidth, cropHeight := width, height
	if width*captureThumbnailHeight > height*captureThumbnailWidth {
		cropWidth = max(1, height*captureThumbnailWidth/captureThumbnailHeight)
	} else {
		cropHeight = max(1, width*captureThumbnailHeight/captureThumbnailWidth)
	}
	cropped := pixbuf.NewSubpixbuf((width-cropWidth)/2, (height-cropHeight)/2, cropWidth, cropHeight)
	return cropped.ScaleSimple(captureThumbnailWidth, captureThumbnailHeight, gdkpixbuf.InterpBilinear), nil
}

func decodeCapturePixels(path string) (*image.NRGBA, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}
	if pixels, ok := img.(*image.NRGBA); ok && pixels.Rect.Min == (image.Point{}) && pixels.Stride == pixels.Rect.Dx()*4 {
		return pixels, nil
	}
	bounds := img.Bounds()
	pixels := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(pixels, pixels.Bounds(), img, bounds.Min, draw.Src)
	return pixels, nil
}
