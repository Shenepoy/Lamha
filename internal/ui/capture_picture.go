package ui

import (
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gdkpixbuf/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/lamha-app/lamha/internal/i18n"
)

// Bound decoder memory use when a history folder contains many large captures.
var capturePictureSlots = make(chan struct{}, 2)

// loadCapturePicture supplies codecs that GTK installations may not include.
// Decoding stays off the GTK thread; cancellation prevents a previous preview
// request from replacing the image after the user selects another capture.
func loadCapturePicture(picture *gtk.Picture, path string, thumbnail bool) func() {
	picture.SetTooltipText("")
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jxl", ".avif":
	default:
		picture.SetFilename(path)
		return func() {}
	}
	picture.SetPaintable(nil)
	var cancelled atomic.Bool
	go func() {
		capturePictureSlots <- struct{}{}
		if cancelled.Load() {
			<-capturePictureSlots
			return
		}
		pixels, err := decodeCapturePixels(path)
		if cancelled.Load() {
			<-capturePictureSlots
			return
		}
		coreglib.IdleAdd(func() {
			defer func() { <-capturePictureSlots }()
			if cancelled.Load() {
				return
			}
			if err != nil {
				picture.SetTooltipText(i18n.Tf("Could not load image: %v", err))
				return
			}
			pixbuf := gdkpixbuf.NewPixbufFromBytes(glib.NewBytes(pixels.Pix), gdkpixbuf.ColorspaceRGB, true, 8, pixels.Rect.Dx(), pixels.Rect.Dy(), pixels.Stride)
			if thumbnail && (pixbuf.Width() > 160 || pixbuf.Height() > 100) {
				// Preserve enough pixels for GTK's cover fit without retaining
				// a full-resolution texture for every history thumbnail.
				width, height := pixbuf.Width(), pixbuf.Height()
				cropWidth, cropHeight := width, height
				if width*100 > height*160 {
					cropWidth = max(1, height*160/100)
				} else {
					cropHeight = max(1, width*100/160)
				}
				pixbuf = pixbuf.NewSubpixbuf((width-cropWidth)/2, (height-cropHeight)/2, cropWidth, cropHeight).ScaleSimple(160, 100, gdkpixbuf.InterpBilinear)
			}
			picture.SetPaintable(gdk.NewTextureForPixbuf(pixbuf))
		})
	}()
	return func() { cancelled.Store(true) }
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
	bounds := img.Bounds()
	pixels := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(pixels, pixels.Bounds(), img, bounds.Min, draw.Src)
	return pixels, nil
}
