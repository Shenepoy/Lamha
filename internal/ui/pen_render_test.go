package ui

import (
	"bytes"
	"fmt"
	"image"
	"path/filepath"
	"testing"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/capture"
)

func TestPenPreviewMatchesCommittedStroke(t *testing.T) {
	paths := map[string][]annotate.Point{
		"dot":        {{X: 50, Y: 50}},
		"clipped":    {{X: -5, Y: 50}, {X: 210, Y: 50}},
		"fractional": {{X: 30.25, Y: 40.5}, {X: 70.5, Y: 85.25}, {X: 160.25, Y: 50.5}},
		"line":       {{X: 30, Y: 50}, {X: 160, Y: 50}},
		"curve":      {{X: 30, Y: 30}, {X: 60, Y: 85}, {X: 100, Y: 20}, {X: 160, Y: 80}},
		"overlap":    {{X: 40, Y: 50}, {X: 41, Y: 50}, {X: 40, Y: 50}, {X: 160, Y: 50}},
	}
	for name, points := range paths {
		for _, width := range []float64{1, 4, 16, 48} {
			t.Run(fmt.Sprintf("%s/%g", name, width), func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "source.png")
				if err := capture.WritePNG(path, image.NewNRGBA(image.Rect(0, 0, 200, 140))); err != nil {
					t.Fatal(err)
				}
				doc, err := annotate.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				stroke := annotate.Stroke{Tool: annotate.ToolPen, Width: width, Color: annotate.RGB(0xe11d48), Points: points}
				preview := cairo.CreateImageSurface(cairo.FormatARGB32, 200, 140)
				drawDraft(cairo.Create(preview), stroke)
				preview.Flush()
				doc.Raster() // Exercise the incremental commit path used by the canvas.
				doc.Add(stroke)
				saved := doc.Render()
				doc.Undo()
				doc.Redo()
				if !bytes.Equal(saved.Pix, doc.Render().Pix) {
					t.Fatal("pen changes after undo and redo")
				}
				data := preview.Data()
				differing := 0
				for y := 0; y < 140; y++ {
					for x := 0; x < 200; x++ {
						a, b := int(data[y*preview.Stride()+x*4+3]), int(saved.NRGBAAt(x, y).A)
						if a-b > 1 || b-a > 1 {
							differing++
						}
					}
				}
				if differing > 0 {
					t.Fatalf("pen changes after release: %d pixels have different coverage", differing)
				}
			})
		}
	}
}

func TestPenSelectionFollowsRenderedCurve(t *testing.T) {
	stroke := annotate.Stroke{Tool: annotate.ToolPen, Width: 2, Points: []annotate.Point{{X: 30, Y: 30}, {X: 60, Y: 85}, {X: 100, Y: 20}, {X: 160, Y: 80}}}
	if !stroke.Hit(annotate.Point{X: 101.25, Y: 27.8125}, 0) {
		t.Fatal("cannot select the smoothed visible curve")
	}
}
