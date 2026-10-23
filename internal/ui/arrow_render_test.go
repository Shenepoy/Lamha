package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"testing"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/capture"
)

func TestArrowPreviewMatchesCommittedStroke(t *testing.T) {
	for _, end := range []annotate.Point{{X: 180, Y: 70}, {X: 60, Y: 110}, {X: 30, Y: 70}, {X: 160.25, Y: 110.5}} {
		for _, width := range []float64{3, 16, 40} {
			t.Run(fmt.Sprintf("%v/%g", end, width), func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "source.png")
				if err := capture.WritePNG(path, image.NewNRGBA(image.Rect(0, 0, 220, 160))); err != nil {
					t.Fatal(err)
				}
				doc, err := annotate.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				stroke := annotate.Stroke{Tool: annotate.ToolArrow, Width: width, Color: annotate.RGB(0xe11d48), X1: 60, Y1: 70, X2: end.X, Y2: end.Y}
				preview := cairo.CreateImageSurface(cairo.FormatARGB32, 220, 160)
				defer preview.Close()
				cr := cairo.Create(preview)
				drawDraft(cr, stroke)
				cr.Close()
				preview.Flush()
				doc.Add(stroke)
				saved := doc.Render()
				data := preview.Data()
				different := 0
				for y := 0; y < 160; y++ {
					for x := 0; x < 220; x++ {
						a, b := int(data[y*preview.Stride()+x*4+3]), int(saved.NRGBAAt(x, y).A)
						if a-b > 1 || b-a > 1 {
							different++
						}
					}
				}
				if different > 0 {
					t.Fatalf("arrow develops fuzzy/different edges after release: %d pixels differ", different)
				}
			})
		}
	}
}
