package ui

import (
	"bytes"
	"embed"
	"fmt"
	"log"
	"math"
	"sync"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gdkpixbuf/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/i18n"
)

// SVGs use the logo's purple plus one neutral. The lighter purple is also
// present in the logo and keeps the accent readable on the dark overlay.
const (
	toolIconPurple      = "#7C2AA8"
	toolIconPurpleDark  = "#AB7AC4"
	toolIconNeutral     = "#24212B"
	toolIconNeutralDark = "#F2ECF7"
)

//go:embed tool-icons/*.svg
var toolIconFiles embed.FS

var toolIconCache sync.Map

type iconInk struct {
	dark, followTheme bool
}

var (
	iconInkOnDark  = iconInk{dark: true}
	iconInkOnLight = iconInk{}
	iconInkThemed  = iconInk{followTheme: true}
)

func (ink iconInk) onDark() bool {
	if ink.followTheme {
		return themePrefersDark()
	}
	return ink.dark
}

type iconDraw func(cr *cairo.Context, w, h float64, ink iconInk, pixelScale int)

func newIconCanvas(draw iconDraw, ink iconInk) *gtk.DrawingArea {
	area := gtk.NewDrawingArea()
	area.SetSizeRequest(28, 28)
	area.SetContentWidth(28)
	area.SetContentHeight(28)
	area.SetDrawFunc(func(_ *gtk.DrawingArea, cr *cairo.Context, width, height int) {
		draw(cr, float64(width), float64(height), ink, max(1, area.ScaleFactor()))
	})
	return area
}

func newDrawnToggle(draw iconDraw, tip string, ink iconInk) *gtk.ToggleButton {
	button := gtk.NewToggleButton()
	button.SetChild(newIconCanvas(draw, ink))
	button.SetTooltipText(tip)
	button.SetHasFrame(false)
	button.AddCSSClass("lamha-tool")
	unfocusable(&button.Widget)
	return button
}

func toolIconName(tool annotate.Tool) string {
	switch tool {
	case annotate.ToolSelect:
		return "select"
	case annotate.ToolMove:
		return "move"
	case annotate.ToolPen:
		return "pen"
	case annotate.ToolArrow:
		return "arrow"
	case annotate.ToolBox:
		return "box"
	case annotate.ToolEllipse:
		return "ellipse"
	case annotate.ToolHighlight:
		return "highlight"
	case annotate.ToolBlur:
		return "blur"
	case annotate.ToolStep:
		return "steps"
	case annotate.ToolText:
		if i18n.Arabic() {
			return "text-ar"
		}
		return "text"
	case annotate.ToolMagicErase:
		return "magic-erase"
	case annotate.ToolAreaErase:
		return "area-erase"
	default:
		return "pen"
	}
}

type toolIconKey struct {
	name string
	size int
	dark bool
}

type cachedToolIcon struct {
	pixbuf *gdkpixbuf.Pixbuf
	err    error
}

func loadToolIcon(name string, size int, dark bool) (*gdkpixbuf.Pixbuf, error) {
	key := toolIconKey{name, size, dark}
	if cached, ok := toolIconCache.Load(key); ok {
		result := cached.(cachedToolIcon)
		return result.pixbuf, result.err
	}
	result := cachedToolIcon{}
	data, err := toolIconFiles.ReadFile("tool-icons/" + name + ".svg")
	if err == nil {
		if dark {
			data = bytes.ReplaceAll(data, []byte(toolIconPurple), []byte(toolIconPurpleDark))
			data = bytes.ReplaceAll(data, []byte(toolIconNeutral), []byte(toolIconNeutralDark))
		}
		loader := gdkpixbuf.NewPixbufLoader()
		loader.SetSize(size, size)
		err = loader.Write(data)
		closeErr := loader.Close()
		if err == nil {
			err = closeErr
		}
		if err == nil {
			result.pixbuf = loader.Pixbuf()
			if result.pixbuf == nil {
				err = fmt.Errorf("SVG loader produced no pixels")
			}
		}
	}
	result.err = err
	if err != nil {
		log.Printf("tool icon %s: %v", name, err)
	}
	toolIconCache.Store(key, result)
	return result.pixbuf, result.err
}

func toolIcon(tool annotate.Tool) iconDraw {
	return func(cr *cairo.Context, w, h float64, ink iconInk, pixelScale int) {
		size := math.Min(24, math.Min(w, h)-4)
		if size <= 0 {
			return
		}
		pixels := max(1, int(math.Round(size*float64(pixelScale))))
		pixbuf, err := loadToolIcon(toolIconName(tool), pixels, ink.onDark())
		if err != nil {
			return
		}
		cr.Save()
		cr.Translate((w-size)/2, (h-size)/2)
		cr.Scale(size/float64(pixels), size/float64(pixels))
		gdk.CairoSetSourcePixbuf(cr, pixbuf, 0, 0)
		cr.Paint()
		cr.Restore()
	}
}
