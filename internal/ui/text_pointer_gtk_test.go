package ui

import (
	"bytes"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/capture"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestTextEditingRealPointer(t *testing.T) {
	if os.Getenv("LAMHA_TEST_TEXT_POINTER") != "1" || os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires Xvfb, Python 3 and XTest; set LAMHA_TEST_TEXT=1 and LAMHA_TEST_TEXT_POINTER=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk.Init()
	ensureTypography()
	ensureToolbarCSS()
	for _, target := range []string{"editor", "overlay"} {
		t.Run(target, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "source.png")
			if err := capture.WritePNG(path, image.NewNRGBA(image.Rect(0, 0, 727, 400))); err != nil {
				t.Fatal(err)
			}
			doc, err := annotate.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			doc.Add(annotate.Stroke{Tool: annotate.ToolText, Text: "Arabic العربية", Width: 8, Color: annotate.RGB(0xe11d48), X1: 220, Y1: 90})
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
			var refresh func()
			if target == "editor" {
				e := &editor{doc: doc, canvas: canvas, host: host, window: window, status: gtk.NewLabel(""), tool: annotate.ToolText, width: 8, selected: -1}
				canvas.SetDrawFunc(e.draw)
				e.bindGestures()
				input = &e.text
				refresh = e.refreshSurface
			} else {
				o := &captureOverlay{doc: doc, canvas: canvas, host: host, window: window, status: gtk.NewLabel(""), tool: annotate.ToolText, width: 8, selected: -1, trace: newCaptureTrace(), mode: CaptureArea}
				canvas.SetDrawFunc(o.draw)
				captureParent := &Window{}
				o.parent = captureParent
				captureParent.overlay = o
				o.bindKeys()
				o.bindGestures()
				input = &o.text
				refresh = o.refreshSurface
			}
			defer input.cancel()
			refresh()
			window.Present()
			settleTextLayout()
			run := func(action string) {
				t.Helper()
				cmd := exec.Command("python3", filepath.Join("testdata", "text_pointer.py"), action)
				var diagnostic bytes.Buffer
				cmd.Stderr = &diagnostic
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				go func() { done <- cmd.Wait() }()
				timeout := time.After(10 * time.Second)
				for {
					select {
					case <-timeout:
						cmd.Process.Kill()
						t.Fatal("pointer test timed out")
					case err := <-done:
						if err != nil {
							t.Fatalf("%v: %s", err, diagnostic.String())
						}
						settleTextLayout()
						return
					default:
						for events := 0; events < 100 && glib.MainContextDefault().Iteration(false); events++ {
						}
						time.Sleep(time.Millisecond)
					}
				}
			}
			run("click")
			if !input.active() || input.replace != 0 || doc.Len() != 1 {
				t.Fatalf("single click did not edit existing text: active=%v replace=%d len=%d", input.active(), input.replace, doc.Len())
			}
			input.entry.SetText("Committed outside العربية")
			run("outside")
			stroke, _ := doc.Stroke(0)
			if input.active() || doc.Len() != 1 || stroke.Text != "Committed outside العربية" {
				t.Fatalf("outside click must only finish editing: active=%v len=%d text=%q", input.active(), doc.Len(), stroke.Text)
			}
			// A separate click can start another label after editing has ended.
			run("outside")
			if !input.active() || input.replace >= 0 {
				t.Fatal("subsequent click did not create a new text draft")
			}
			input.cancel()
			stroke.Text = "Arabic العربية"
			stroke.X1, stroke.Y1 = 220, 90
			doc.Replace(0, stroke)
			refresh()
			canvas.QueueDraw()
			settleTextLayout()
			run("click")
			if !input.active() || input.replace != 0 {
				t.Fatal("could not reopen existing text after outside click")
			}
			originalCenter := input.draft.pos.X
			run("drag")
			if !input.active() || input.draft.pos.X != originalCenter+50 || input.draft.pos.Y != 120 {
				t.Fatalf("holding open editor did not move draft: %+v", input.draft)
			}
			input.cancel()
			refresh()
			canvas.QueueDraw()
			settleTextLayout()
			run("drag")
			stroke, _ = doc.Stroke(0)
			if input.active() || doc.Len() != 1 || stroke.X1 != 270 || stroke.Y1 != 120 {
				t.Fatalf("hold-drag edited or failed to move text: active=%v stroke=%+v", input.active(), stroke)
			}
		})
	}
}
