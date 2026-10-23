package ui

import (
	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/capture"
	"github.com/lamha-app/lamha/internal/i18n"
)

func settleTextLayout() {
	until := time.Now().Add(100 * time.Millisecond)
	for time.Now().Before(until) {
		for glib.MainContextDefault().Iteration(false) {
		}
		time.Sleep(time.Millisecond)
	}
}

func TestTextEditingFitsCanvas(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires an isolated GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	ensureTypography()
	ensureToolbarCSS()
	defer i18n.SetLanguage("system")
	for _, language := range []string{"en", "ar"} {
		t.Run(language, func(t *testing.T) {
			i18n.SetLanguage(language)
			window := gtk.NewWindow()
			defer window.Destroy()
			window.SetDefaultSize(727, 280)
			host := gtk.NewOverlay()
			host.SetDirection(gtk.TextDirLTR)
			host.SetChild(gtk.NewDrawingArea())
			window.SetChild(host)
			window.Present()
			settleTextLayout()
			view := annotate.Fit(727, 280, 727, 280)
			var input textInput
			defer input.cancel()
			input.start(host, view, annotate.Point{X: 475, Y: 38}, annotate.RGB(0xffffff), 30, "عربي", 0, nil)
			settleTextLayout()
			layout := input.entry.CreatePangoLayout(input.entry.Text())
			layout.SetAttributes(input.entry.Attributes())
			_, logical := layout.PixelExtents()
			needed := logical.Width() + 24
			if input.entry.AllocatedWidth() < needed {
				t.Errorf("Arabic text is clipped: editor width=%d, text needs=%d", input.entry.AllocatedWidth(), needed)
			}
			if input.entry.Direction() != gtk.TextDirLTR {
				t.Error("UI language mirrored the canvas-coordinate text editor")
			}
			initialWidth := input.entry.AllocatedWidth()
			input.entry.SetText("عربي عربي")
			settleTextLayout()
			if input.entry.AllocatedWidth() <= initialWidth {
				t.Error("input did not grow to fit Arabic")
			}
			if right := input.entry.MarginStart() + input.entry.AllocatedWidth(); right > host.AllocatedWidth() {
				t.Errorf("growing input escaped the canvas: x=%d width=%d right=%d canvas=%d", input.entry.MarginStart(), input.entry.AllocatedWidth(), right, host.AllocatedWidth())
			}
			// Resize and long text must keep the input inside the canvas;
			// GTK may scroll long content internally but must retain a caret.
			input.cancel()
			input.start(host, view, annotate.Point{X: 700, Y: 260}, annotate.RGB(0xffffff), 48, "Arabic العربية and Latin — a long label", -1, nil)
			settleTextLayout()
			if right := input.entry.MarginStart() + input.entry.AllocatedWidth(); right > host.AllocatedWidth() {
				t.Errorf("text editor extends past right edge: %d > %d", right, host.AllocatedWidth())
			}
			if bottom := input.entry.MarginTop() + input.entry.AllocatedHeight(); bottom > host.AllocatedHeight() {
				t.Errorf("text editor extends past bottom edge: %d > %d", bottom, host.AllocatedHeight())
			}
			if math.Abs(float64(host.AllocatedWidth()-727)) > 1 {
				t.Error("text editor resized the canvas")
			}
		})
	}
}

func TestTextEditingStyleIsDraftUntilCommit(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires an isolated GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	ensureTypography()
	ensureToolbarCSS()
	for _, target := range []string{"editor", "overlay"} {
		t.Run(target, func(t *testing.T) {
			original := annotate.Stroke{Tool: annotate.ToolText, Text: "عربي", X1: 150, Y1: 40, Width: 8, Color: annotate.RGB(0xffffff)}
			doc := &annotate.Document{}
			doc.Add(original)
			host := gtk.NewOverlay()
			host.SetChild(gtk.NewDrawingArea())
			canvas := gtk.NewDrawingArea()
			var input *textInput
			var setWidth func(float64)
			var setColor func(int)
			if target == "editor" {
				e := &editor{doc: doc, canvas: canvas, selected: 0, color: original.Color, width: original.Width}
				input, setWidth, setColor = &e.text, e.setWidth, e.setColorIndex
			} else {
				o := &captureOverlay{doc: doc, canvas: canvas, selected: 0, color: original.Color, width: original.Width}
				input, setWidth, setColor = &o.text, o.setWidth, o.setColorIndex
			}
			defer input.cancel()
			view := annotate.Fit(727, 280, 727, 280)
			input.beginReplace(host, view, original, 0, nil)
			before := input.entry.Attributes().String()
			setWidth(12)
			if input.entry.Attributes().String() == before {
				t.Error("editing field did not resize when width changed")
			}
			before = input.entry.Attributes().String()
			setColor(4)
			if input.entry.Attributes().String() == before {
				t.Error("editing field did not update when color changed")
			}
			input.entry.SetText("Changed عربي")
			input.setStyle(annotate.RGB(0), 12)
			if !input.entry.HasCSSClass("lamha-text-entry-light") {
				t.Error("black text is unreadable on the editing background")
			}
			input.cancel()
			got, _ := doc.Stroke(0)
			if got.Width != original.Width || got.Color != original.Color || got.Text != original.Text {
				t.Fatal("cancelling text editing changed the original mark")
			}
			input.beginReplace(host, view, original, 0, nil)
			setWidth(12)
			setColor(4)
			input.entry.SetText("Changed عربي")
			if selected := applyTextCommit(doc, input); selected != 0 || doc.Len() != 1 {
				t.Fatal("committing did not replace the existing label")
			}
			got, _ = doc.Stroke(0)
			if got.Text != "Changed عربي" || got.Width != 12 || got.Color != editorColors[4].color || math.Abs((got.X1+annotate.MeasureText(got.Text, got.Width).Width/2)-(original.X1+annotate.MeasureText(original.Text, original.Width).Width/2)) > 0.01 || got.Y1 != original.Y1 {
				t.Fatalf("committed text/style/position differs from editing draft: %+v", got)
			}
		})
	}
}

func TestTextEditingAnchor(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires GTK")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	ensureTypography()
	ensureToolbarCSS()
	window := gtk.NewWindow()
	defer window.Destroy()
	window.SetDefaultSize(727, 400)
	host := gtk.NewOverlay()
	host.SetDirection(gtk.TextDirLTR)
	host.SetChild(gtk.NewDrawingArea())
	window.SetChild(host)
	window.Present()
	settleTextLayout()
	for _, scale := range []float64{0.5, 1, 1.5} {
		for _, text := range []string{"الكتابة بالعربي", "Latin accents Éclair"} {
			var input textInput
			view := annotate.Fit(int(727/scale), int(400/scale), 727, 400)
			input.start(host, view, view.ToImage(200, 100), annotate.RGB(0xe11d48), 8, text, 0, nil)
			settleTextLayout()
			object := coreglib.BaseObject(input.entry.FirstChild()).WalkCast(func(object coreglib.Objector) bool { _, ok := object.(*gtk.Text); return ok })
			child := object.(*gtk.Text)
			bounds, _ := child.ComputeBounds(host)
			actual, _ := child.ComputeCursorExtents(0)
			desired := annotate.TextStartCursor(text, 8)
			dx := float64(bounds.X()+actual.X()) - (200 - annotate.MeasureText(text, 8).Width*view.Scale/2 + desired.X*view.Scale)
			dy := float64(bounds.Y()+actual.Y()) - (100 + desired.Y*view.Scale)
			if math.Abs(dx) > 1.5 || math.Abs(dy) > 2 {
				t.Errorf("%s editing moves glyph origin: dx=%.2f dy=%.2f", text, dx, dy)
			}
			input.cancel()
		}
	}
}

func TestTextEditingCaptureStackKeepsEarlierWindow(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires isolated GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	parent := &Window{}
	makeLayer := func(name string) *captureOverlay {
		window := gtk.NewWindow()
		window.SetDefaultSize(400, 200)
		canvas := gtk.NewDrawingArea()
		canvas.SetFocusable(true)
		host := gtk.NewOverlay()
		host.SetChild(canvas)
		window.SetChild(host)
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte("original pixels"), 0600); err != nil {
			t.Fatal(err)
		}
		keys := gtk.NewEventControllerKey()
		keys.SetPropagationPhase(gtk.PhaseCapture)
		window.AddController(keys)
		layer := &captureOverlay{parent: parent, window: window, host: host, canvas: canvas, keysCtl: keys, staging: path, width: 12, selected: 2, selection: image.Rect(10, 10, 100, 80)}
		parent.pushOverlay(layer)
		window.Present()
		settleTextLayout()
		return layer
	}
	bottom := makeLayer("bottom.png")
	defer bottom.dismiss(nil)
	originalPath := bottom.staging
	top := makeLayer("top.png")
	if bottom.fading || !bottom.window.Visible() || bottom.keysCtl.PropagationPhase() != gtk.PhaseNone || bottom.host.CanTarget() {
		t.Fatal("lower screenshot was closed/hidden or still accepts input")
	}
	if top.keysCtl.PropagationPhase() != gtk.PhaseCapture || !top.host.CanTarget() {
		t.Fatal("top capture cannot receive input")
	}
	top.dismiss(nil)
	settleTextLayout()
	if bottom.staging != originalPath || bottom.fading || !bottom.window.Visible() || bottom.keysCtl.PropagationPhase() != gtk.PhaseCapture || !bottom.host.CanTarget() || bottom.selected != 2 || bottom.width != 12 {
		t.Fatal("closing top changed the previous screenshot")
	}
	if data, err := os.ReadFile(originalPath); err != nil || string(data) != "original pixels" {
		t.Fatal("lower screenshot pixels were removed or overwritten")
	}
}

func TestTextEditingGrowsAroundCenter(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires GTK")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	ensureTypography()
	ensureToolbarCSS()
	window := gtk.NewWindow()
	defer window.Destroy()
	window.SetDefaultSize(727, 400)
	host := gtk.NewOverlay()
	host.SetDirection(gtk.TextDirLTR)
	host.SetChild(gtk.NewDrawingArea())
	window.SetChild(host)
	window.Present()
	settleTextLayout()
	var input textInput
	defer input.cancel()
	input.start(host, annotate.Fit(727, 400, 727, 400), annotate.Point{X: 300, Y: 100}, annotate.RGB(0xe11d48), 8, "ا", -1, nil)
	settleTextLayout()
	firstLeft, firstWidth := input.entry.MarginStart(), input.entry.AllocatedWidth()
	for _, text := range []string{"ال", "الك", "الكت", "الكتا", "الكتابة", "الكتابة بالعربي", "الكتابة بالعربي mixed Latin 123"} {
		input.entry.SetText(text)
		settleTextLayout()
		center := float64(input.entry.MarginStart()) + float64(input.entry.AllocatedWidth())/2
		if math.Abs(center-300) > 0.5 {
			t.Errorf("typing %q moved center to %.2f", text, center)
		}
		object := coreglib.BaseObject(input.entry.FirstChild()).WalkCast(func(object coreglib.Objector) bool { _, ok := object.(*gtk.Text); return ok })
		child := object.(*gtk.Text)
		bounds, _ := child.ComputeBounds(host)
		cursor, _ := child.ComputeCursorExtents(0)
		metrics := annotate.MeasureText(text, 8)
		start := annotate.TextStartCursor(text, 8)
		left := float64(bounds.X()+cursor.X()) - start.X
		if math.Abs(left-(300-metrics.Width/2)) > 1.5 {
			t.Errorf("typing %q disagrees with saved position: left %.2f expected %.2f", text, left, 300-metrics.Width/2)
		}
		if top := float64(bounds.Y()+cursor.Y()) - start.Y; math.Abs(top-100) > 1 {
			t.Errorf("typing %q moved origin Y %.2f", text, top)
		}
	}
	if input.entry.AllocatedWidth() <= firstWidth || input.entry.MarginStart() >= firstLeft || input.entry.MarginStart()+input.entry.AllocatedWidth() <= firstLeft+firstWidth {
		t.Fatal("field did not grow on both sides")
	}
	stroke := input.commit()
	if math.Abs(stroke.X1+annotate.MeasureText(stroke.Text, stroke.Width).Width/2-300) > 0.01 {
		t.Fatal("commit changed center")
	}
}

func TestTextEditingHandoffPreparesCanvasBeforeUnmap(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires isolated GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	ensureTypography()
	ensureToolbarCSS()
	for _, target := range []string{"editor", "overlay"} {
		for _, action := range []string{"commit", "cancel"} {
			t.Run(target+"/"+action, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "source.png")
				if err := capture.WritePNG(path, image.NewNRGBA(image.Rect(0, 0, 727, 400))); err != nil {
					t.Fatal(err)
				}
				doc, err := annotate.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				doc.Add(annotate.Stroke{Tool: annotate.ToolText, Text: "Original عربي", Width: 8, Color: annotate.RGB(0xe11d48), X1: 220, Y1: 90})
				window := gtk.NewWindow()
				defer window.Destroy()
				window.SetDefaultSize(727, 400)
				canvas := gtk.NewDrawingArea()
				canvas.SetFocusable(true)
				host := gtk.NewOverlay()
				host.SetChild(canvas)
				host.SetDirection(gtk.TextDirLTR)
				window.SetChild(host)
				var input *textInput
				var begin func(annotate.Point) bool
				var commit func()
				var cancel func() bool
				var surface func() *cairo.Surface
				if target == "editor" {
					e := &editor{doc: doc, canvas: canvas, host: host, window: window, status: gtk.NewLabel(""), tool: annotate.ToolText, width: 8, selected: -1}
					canvas.SetDrawFunc(e.draw)
					e.refreshSurface()
					input = &e.text
					begin = e.beginTextEdit
					commit = e.commitTyping
					cancel = e.keyActions().escape
					surface = func() *cairo.Surface { return e.surface }
				} else {
					o := &captureOverlay{doc: doc, canvas: canvas, host: host, window: window, status: gtk.NewLabel(""), tool: annotate.ToolText, width: 8, selected: -1, trace: newCaptureTrace(), mode: CaptureArea}
					canvas.SetDrawFunc(o.draw)
					o.refreshSurface()
					input = &o.text
					begin = o.beginTextEdit
					commit = o.commitTyping
					cancel = o.keyActions().escape
					surface = func() *cairo.Surface { return o.surface }
				}
				defer input.cancel()
				window.Present()
				settleTextLayout()
				if !begin(annotate.Point{X: 250, Y: 110}) {
					t.Fatal("text edit did not open")
				}
				settleTextLayout()
				input.entry.SetText("Changed عربي")
				oldSurface := surface()
				unmapped := false
				input.entry.ConnectUnmap(func() {
					unmapped = true
					stroke, _ := doc.Stroke(0)
					want := "Changed عربي"
					if action == "cancel" {
						want = "Original عربي"
					}
					if stroke.Text != want {
						t.Errorf("editor disappeared before document was ready: got %q want %q", stroke.Text, want)
					}
					if input.active() {
						t.Error("editor disappeared before edit state was finalized")
					}
					if surface() == oldSurface {
						t.Error("editor disappeared before replacement canvas was prepared")
					}
				})
				if action == "commit" {
					commit()
				} else {
					cancel()
				}
				if !unmapped {
					t.Error("text editor remained mapped")
				}
			})
		}
	}
}
