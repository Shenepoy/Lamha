package ui

import (
	"math"

	"github.com/diamondburned/gotk4/pkg/cairo"
	"github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/brand"
	"github.com/lamha-app/lamha/internal/capture"
	"github.com/lamha-app/lamha/internal/i18n"
	"github.com/lamha-app/lamha/internal/keys"
	"github.com/lamha-app/lamha/internal/prefs"
)

var editorColors = []struct {
	name  string
	color annotate.Color
}{
	{"Red", annotate.RGB(0xe11d48)},
	{"Orange", annotate.RGB(0xea580c)},
	{"Yellow", annotate.RGB(0xfacc15)},
	{"Green", annotate.RGB(0x16a34a)},
	{"Blue", annotate.RGB(0x2563eb)},
	{"White", annotate.RGB(0xffffff)},
	{"Black", annotate.RGB(0x111827)},
}

func colorName(name string) string {
	return i18n.T(name)
}

func editorHint() string {
	return i18n.T("Click a mark to move or restyle it. Double-click text to edit.")
}

type editor struct {
	parent        *Window
	window        *gtk.Window
	canvas        *gtk.DrawingArea
	status        *gtk.Label
	copyOnSave    *gtk.ToggleButton
	undoButton    *gtk.Button
	redoButton    *gtk.Button
	stroke        *strokeControl
	tools         *toolSwitcher
	colors        *colorSwitcher
	doc           *annotate.Document
	path          string
	surface       *cairo.Surface
	tool          annotate.Tool
	color         annotate.Color
	width         float64
	draft         *annotate.Stroke
	view          annotate.View
	selected      int
	moving        bool
	moveLast      annotate.Point
	cursorX       float64
	cursorY       float64
	cursorIn      bool
	magnifierSize float64
	host          *gtk.Overlay
	text          textInput
	redraw        redrawPump
	lens          *magnifierLens
	stepPop       *stepNumberPop
	justDragged   bool
	windowClose   glib.SignalHandle
	canvasResize  glib.SignalHandle
}

func (w *Window) openEditor(path string) {
	if w.editor != nil {
		w.editor.close()
	}

	doc, err := annotate.Open(path)
	if err != nil {
		w.status.SetText(i18n.Tf("Could not open capture for annotation: %v", err))
		return
	}

	ed := &editor{
		parent:        w,
		doc:           doc,
		path:          path,
		tool:          annotate.ToolPen,
		color:         editorColors[0].color,
		width:         8,
		selected:      -1,
		magnifierSize: defaultMagnifier,
	}
	ed.build()
	ed.refreshSurface()
	ed.window.Present()
	w.editor = ed
}

func (e *editor) build() {
	if app := e.parent.window.Application(); app != nil {
		win := gtk.NewApplicationWindow(app)
		win.SetResizable(true)
		e.window = &win.Window
	} else {
		e.window = gtk.NewWindow()
		e.window.SetResizable(true)
	}
	e.window.SetTitle(i18n.T("Annotate capture"))
	e.window.SetIconName(brand.Name)
	e.window.SetDecorated(true)
	e.window.SetHideOnClose(false)
	applyDirection(&e.window.Widget)
	e.window.SetDefaultSize(1100, 760)
	e.windowClose = e.window.ConnectCloseRequest(func() bool {
		e.close()
		return true
	})

	keysCtl := gtk.NewEventControllerKey()
	keysCtl.SetPropagationPhase(gtk.PhaseCapture)
	keysCtl.SetPropagationLimit(gtk.LimitNone)
	keysCtl.ConnectKeyPressed(func(keyval, keycode uint, state gdk.ModifierType) bool {
		if e.text.active() {
			if keyval == gdk.KEY_Escape {
				e.cancelTyping()
				e.status.SetText(editorHint())
				e.canvas.QueueDraw()
				return true
			}
			return false
		}
		return handleAnnotateKey(keyval, state, e.keyActions())
	})
	e.window.AddController(keysCtl)
	bindStrokeScroll(&e.window.Widget, func() float64 { return e.width }, e.setWidth)

	header := gtk.NewHeaderBar()
	header.SetShowTitleButtons(true)
	e.window.SetTitlebar(header)
	e.window.AddCSSClass("lamha-editor")

	ensureToolbarCSS()

	e.undoButton = newIconButton("edit-undo-symbolic", withKey(i18n.T("Undo"), keys.Undo))
	e.undoButton.SetSensitive(false)
	e.undoButton.ConnectClicked(e.undo)
	header.PackStart(e.undoButton)

	e.redoButton = newIconButton("edit-redo-symbolic", withKey(i18n.T("Redo"), keys.Redo))
	e.redoButton.SetSensitive(false)
	e.redoButton.ConnectClicked(e.redo)
	header.PackStart(e.redoButton)

	save := newIconButton("document-save-symbolic", withKey(i18n.T("Save"), keys.Save))
	save.SetCSSClasses([]string{"suggested-action"})
	save.ConnectClicked(e.save)
	header.PackEnd(save)

	e.copyOnSave = newIconToggle("edit-copy-symbolic", i18n.T("Also copy to clipboard when saving"))
	e.copyOnSave.SetActive(true)
	header.PackEnd(e.copyOnSave)

	root := gtk.NewBox(gtk.OrientationVertical, 0)

	chrome := gtk.NewBox(gtk.OrientationHorizontal, 8)
	chrome.AddCSSClass("lamha-editor-bar")
	chrome.AddCSSClass("toolbar")
	chrome.SetHAlign(gtk.AlignFill)
	chrome.SetVAlign(gtk.AlignStart)
	chrome.SetVExpand(false)
	if i18n.RTL() {
		chrome.SetDirection(gtk.TextDirRTL)
	}

	tools := gtk.NewBox(gtk.OrientationHorizontal, 2)
	tools.SetVAlign(gtk.AlignCenter)
	tools.SetHAlign(gtk.AlignStart)
	tools.SetHExpand(true)
	tools.AddCSSClass("lamha-editor-chrome")
	e.tools = appendToolToggles(tools, editorTools(), e.tool, iconInkThemed, e.setTool)
	chrome.Append(tools)

	sep := gtk.NewSeparator(gtk.OrientationVertical)
	sep.SetVExpand(false)
	sep.SetVAlign(gtk.AlignFill)
	chrome.Append(sep)

	e.colors = appendColorSwatches(chrome, 0, e.setColorIndex)

	e.stroke = newStrokeControl(e.width, true, themePrefersDark(), strokeWidthTip(), e.setWidth)
	chrome.Append(e.stroke.box)
	root.Append(chrome)

	e.canvas = gtk.NewDrawingArea()
	e.canvas.SetHExpand(true)
	e.canvas.SetVExpand(true)
	e.canvas.SetFocusable(true)
	e.canvas.SetCursorFromName(cursorForTool(e.tool))
	e.canvas.SetDrawFunc(e.draw)
	e.canvasResize = e.canvas.ConnectResize(func(width, height int) {
		size := e.doc.Size()
		e.text.relayout(annotate.Fit(size.X, size.Y, width, height))
	})
	e.stepPop = newStepNumberPop(e.nudgeStep)
	e.bindGestures()
	bindCursorTracking(e.canvas, func(x, y float64) {
		e.cursorX, e.cursorY = x, y
		e.cursorIn = true
		e.updateLens()
		if toolCursorDiameter(e.tool, e.width) > 0 {
			e.canvas.QueueDraw()
		}
	}, func() {
		e.cursorIn = false
		e.updateLens()
		if toolCursorDiameter(e.tool, e.width) > 0 {
			e.canvas.QueueDraw()
		}
	})

	e.host = gtk.NewOverlay()
	e.host.SetDirection(gtk.TextDirLTR)
	e.host.SetChild(e.canvas)
	e.lens = newMagnifierLens()
	e.lens.setSize(e.magnifierSize)
	e.lens.attach(e.host)

	e.status = gtk.NewLabel(editorHint())
	e.status.SetWrap(true)
	e.status.SetJustify(gtk.JustifyCenter)
	styleDim(e.status)
	statusBox := gtk.NewBox(gtk.OrientationHorizontal, 0)
	statusBox.AddCSSClass("osd")
	statusBox.AddCSSClass("lamha-editor-status")
	statusBox.SetHAlign(gtk.AlignCenter)
	statusBox.SetVAlign(gtk.AlignEnd)
	statusBox.SetMarginBottom(10)
	statusBox.Append(e.status)
	e.host.AddOverlay(statusBox)

	e.host.SetCSSClasses([]string{"lamha-canvas-host", "view"})
	e.host.SetHExpand(true)
	e.host.SetVExpand(true)
	root.Append(e.host)

	e.window.SetChild(root)
}

func (e *editor) close() {
	win := e.window
	if win == nil {
		return
	}
	e.text.cancel()
	e.hideStepPop()
	e.lens.release()
	e.canvas.SetDrawFunc(nil)
	e.canvas.HandlerDisconnect(e.canvasResize)
	win.HandlerDisconnect(e.windowClose)
	win.SetVisible(false)
	win.SetChild(nil)
	win.Destroy()
	replaceImageSurface(&e.surface, nil)
	e.parent.editor = nil
	*e = editor{}
}

func (e *editor) refreshChromeTheme() {
	if e == nil {
		return
	}
	if e.stroke != nil {
		e.stroke.SetDark(themePrefersDark())
	}
	if e.tools != nil {
		e.tools.queueDraw()
	}
	if e.colors != nil {
		e.colors.queueDraw()
	}
}

func (e *editor) bindGestures() {
	click := gtk.NewGestureClick()
	click.SetButton(gdk.BUTTON_PRIMARY)
	commitTextOnRelease := false
	var textPointer textPointer
	click.ConnectPressed(func(nPress int, x, y float64) {
		commitTextOnRelease = e.text.active()
		if commitTextOnRelease {
			return
		}
		if nPress >= 2 && e.beginTextEdit(e.view.ToImage(x, y)) {
			click.SetState(gtk.EventSequenceClaimed)
		}
	})
	click.ConnectReleased(func(nPress int, x, y float64) {
		if nPress < 1 {
			return
		}
		if e.text.active() {
			// A click on the canvas finishes typing. The release of the
			// double-click that opened editing must leave the input open.
			if commitTextOnRelease {
				e.commitTyping()
				e.canvas.QueueDraw()
				e.status.SetText(editorHint())
			}
			return
		}
		point := e.view.ToImage(x, y)
		if e.tool == annotate.ToolSelect || e.tool == annotate.ToolMove {
			if e.justDragged {
				e.justDragged = false
				e.maybeShowStepPop(e.selected)
				e.refreshActions()
				e.canvas.QueueDraw()
				return
			}
			e.selected = e.doc.Hit(point)
			if stroke, ok := e.doc.Stroke(e.selected); ok {
				e.adoptStroke(stroke)
			}
			e.maybeShowStepPop(e.selected)
			e.refreshActions()
			e.canvas.QueueDraw()
			return
		}
		if e.tool == annotate.ToolText {
			if textPointer.dragged {
				return
			}
			e.justDragged = false
			if e.beginTextEdit(point) {
				return
			}
			e.commitTyping()
			e.text.begin(e.host, e.view, point, e.color, e.width, func() {
				e.commitTyping()
				e.refreshSurface()
				e.canvas.QueueDraw()
				e.status.SetText(editorHint())
			})
			e.status.SetText(i18n.T("Type, then Enter to place. Escape cancels."))
			e.updateLens()
			e.canvas.QueueDraw()
			return
		}
		if e.tool != annotate.ToolStep {
			return
		}
		e.selected = -1
		e.doc.Add(annotate.Stroke{
			Tool:   annotate.ToolStep,
			Color:  e.color,
			Width:  e.width,
			X1:     point.X,
			Y1:     point.Y,
			Points: []annotate.Point{point},
			Step:   e.doc.NextStep(),
		})
		e.refreshSurface()
		e.canvas.QueueDraw()
	})
	e.canvas.AddController(click)

	drag := gtk.NewGestureDrag()
	drag.SetButton(gdk.BUTTON_PRIMARY)
	drag.ConnectDragBegin(func(startX, startY float64) {
		if e.text.active() {
			return
		}
		start := e.view.ToImage(startX, startY)
		textPointer.begin(e.doc, e.tool, start)
		if e.tool == annotate.ToolText {
			if textPointer.hit >= 0 {
				e.selected = textPointer.hit
				e.moveLast = start
			}
			return
		}
		e.hideStepPop()
		if e.tool == annotate.ToolSelect || e.tool == annotate.ToolMove {
			if hit := e.doc.Hit(start); hit >= 0 {
				e.selected = hit
				if stroke, ok := e.doc.Stroke(hit); ok {
					e.adoptStroke(stroke)
				}
				e.moving = true
				e.moveLast = start
				e.draft = nil
				e.beginLiveMove()
				e.canvas.SetCursorFromName("grabbing")
				e.canvas.QueueDraw()
				return
			}
			if e.tool == annotate.ToolMove && e.selected >= 0 {
				e.moving = true
				e.moveLast = start
				e.beginLiveMove()
				e.canvas.SetCursorFromName("grabbing")
			} else {
				e.selected = -1
			}
			e.draft = nil
			e.canvas.QueueDraw()
			return
		}
		if toolPlacesOnClick(e.tool) {
			return
		}
		e.selected = -1
		e.draft = &annotate.Stroke{
			Tool:   e.tool,
			Color:  e.color,
			Width:  e.width,
			X1:     start.X,
			Y1:     start.Y,
			X2:     start.X,
			Y2:     start.Y,
			Points: []annotate.Point{start},
		}
		e.canvas.QueueDraw()
	})
	drag.ConnectDragUpdate(func(offsetX, offsetY float64) {
		if e.text.active() {
			return
		}
		startX, startY, ok := drag.StartPoint()
		if !ok {
			return
		}
		point := e.view.ToImage(startX+offsetX, startY+offsetY)
		if e.tool == annotate.ToolText && textPointer.update(offsetX, offsetY) && !e.moving {
			e.moving = true
			e.beginLiveMove()
			e.canvas.SetCursorFromName("grabbing")
		}
		if e.moving && e.selected >= 0 {
			e.doc.Move(e.selected, point.X-e.moveLast.X, point.Y-e.moveLast.Y)
			e.moveLast = point
			e.queueFrame()
			return
		}
		if e.draft == nil {
			return
		}
		e.draft.X2 = point.X
		e.draft.Y2 = point.Y
		if e.draft.Tool == annotate.ToolPen || e.draft.Tool == annotate.ToolMagicErase {
			e.draft.Points = append(e.draft.Points, point)
		}
		e.queueFrame()
	})
	drag.ConnectDragEnd(func(offsetX, offsetY float64) {
		if e.moving {
			e.moving = false
			e.justDragged = e.tool != annotate.ToolText
			e.refreshSurface()
			e.maybeShowStepPop(e.selected)
			e.canvas.SetCursorFromName(cursorForTool(e.tool))
			e.canvas.QueueDraw()
			e.status.SetText(i18n.Tf("Moved the selected mark. Arrow keys nudge. %s.", withKey(i18n.T("Duplicate"), keys.Duplicate)))
			return
		}
		if e.draft == nil {
			return
		}
		stroke := *e.draft
		e.draft = nil
		if !strokeReady(stroke) {
			return
		}
		e.doc.Add(stroke)
		e.refreshSurface()
		e.canvas.QueueDraw()
	})
	e.canvas.AddController(drag)
}

func (e *editor) draw(_ *gtk.DrawingArea, cr *cairo.Context, width, height int) {
	size := e.doc.Size()
	e.view = annotate.Fit(size.X, size.Y, width, height)

	cr.SetSourceRGB(0.11, 0.12, 0.14)
	cr.Paint()
	if e.surface == nil {
		return
	}

	cr.Save()
	cr.Translate(e.view.OffsetX, e.view.OffsetY)
	cr.Scale(e.view.Scale, e.view.Scale)
	paintSurface(cr, e.surface, cairo.FilterGood)
	if stroke, ok := e.doc.Stroke(e.selected); ok {
		if e.moving {
			drawDraft(cr, stroke)
		}
		drawSelectedStroke(cr, stroke)
	}
	if e.text.active() && e.text.entry == nil && e.text.draft.text != "" {
		drawDraft(cr, e.text.draft.stroke())
	}
	if e.draft != nil {
		drawDraft(cr, *e.draft)
	}
	cr.Restore()
	if e.cursorIn && !e.moving && !e.text.active() {
		drawToolCursor(cr, e.tool, e.width, e.view.Scale, e.cursorX, e.cursorY)
	}
}

func drawDraft(cr *cairo.Context, stroke annotate.Stroke) {
	r := float64(stroke.Color.R) / 255
	g := float64(stroke.Color.G) / 255
	b := float64(stroke.Color.B) / 255
	width := math.Max(stroke.Width, 1)

	switch stroke.Tool {
	case annotate.ToolPen, annotate.ToolMagicErase:
		if stroke.Tool == annotate.ToolMagicErase {
			width = math.Max(width, 8)
			cr.SetSourceRGBA(0.85, 0.2, 0.35, 0.4)
		} else {
			cr.SetSourceRGB(r, g, b)
		}
		annotate.PaintPenPath(cr, stroke.Points, width)
	case annotate.ToolArrow:
		cr.SetSourceRGB(r, g, b)
		annotate.PaintArrow(cr, stroke.X1, stroke.Y1, stroke.X2, stroke.Y2, width)
	case annotate.ToolEllipse:
		x, y, w, h := draftRect(stroke)
		cr.SetSourceRGB(r, g, b)
		cr.SetLineWidth(width)
		drawEllipsePath(cr, x, y, w, h)
		cr.Stroke()
	case annotate.ToolText:
		annotate.PaintText(cr, stroke.X1, stroke.Y1, stroke.Text, r, g, b, width)
	case annotate.ToolBox, annotate.ToolBlur, annotate.ToolAreaErase:
		x, y, w, h := draftRect(stroke)
		cr.SetSourceRGB(r, g, b)
		cr.SetLineWidth(width)
		if stroke.Tool != annotate.ToolBox {
			cr.SetDash([]float64{8, 6}, 0)
		}
		if stroke.Tool == annotate.ToolAreaErase {
			cr.SetSourceRGBA(0.85, 0.2, 0.35, 0.28)
			cr.Rectangle(x, y, w, h)
			cr.Fill()
			cr.SetSourceRGB(0.85, 0.2, 0.35)
		}
		cr.Rectangle(x, y, w, h)
		cr.Stroke()
		cr.SetDash(nil, 0)
	case annotate.ToolHighlight:
		x, y, w, h := draftRect(stroke)
		cr.SetSourceRGBA(r, g, b, 0.38)
		cr.Rectangle(x, y, w, h)
		cr.Fill()
	}
}

func strokeReady(stroke annotate.Stroke) bool {
	switch stroke.Tool {
	case annotate.ToolBox, annotate.ToolHighlight, annotate.ToolBlur, annotate.ToolAreaErase, annotate.ToolArrow, annotate.ToolEllipse:
		return math.Hypot(stroke.X2-stroke.X1, stroke.Y2-stroke.Y1) >= 2
	case annotate.ToolText:
		return stroke.Text != ""
	default:
		return len(stroke.Points) > 0
	}
}

func draftRect(stroke annotate.Stroke) (x, y, w, h float64) {
	x1, x2 := stroke.X1, stroke.X2
	y1, y2 := stroke.Y1, stroke.Y2
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	return x1, y1, x2 - x1, y2 - y1
}

func drawEllipsePath(cr *cairo.Context, x, y, w, h float64) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	cr.Save()
	cr.Translate(x+w/2, y+h/2)
	cr.Scale(w/2, h/2)
	cr.Arc(0, 0, 1, 0, 2*math.Pi)
	cr.Restore()
}

func (e *editor) queueFrame() {
	e.redraw.request(func() {
		if e.canvas != nil {
			e.canvas.QueueDraw()
		}
	})
}

func (e *editor) beginLiveMove() {
	if e.selected < 0 {
		return
	}
	replaceImageSurface(&e.surface, e.doc.RenderExcept(e.selected))
	e.updateLens()
}

func (e *editor) skipStroke() int {
	if e.moving && e.selected >= 0 {
		return e.selected
	}
	if e.text.active() && e.text.replace >= 0 {
		return e.text.replace
	}
	return -1
}

func (e *editor) refreshSurface() {
	if skip := e.skipStroke(); skip >= 0 {
		replaceImageSurface(&e.surface, e.doc.RenderExcept(skip))
	} else {
		replaceImageSurface(&e.surface, e.doc.Raster())
	}
	e.refreshActions()
	e.updateLens()
}

func (e *editor) updateLens() {
	if e.lens == nil || e.canvas == nil || e.doc == nil {
		return
	}
	if !e.cursorIn || e.moving || e.draft != nil || e.text.active() {
		e.lens.hide()
		return
	}
	size := e.doc.Size()
	e.view = annotate.Fit(size.X, size.Y, e.canvas.AllocatedWidth(), e.canvas.AllocatedHeight())
	e.lens.follow(e.view, e.doc.Raster(), e.cursorX, e.cursorY, e.canvas.AllocatedWidth(), e.canvas.AllocatedHeight())
}

func (e *editor) beginTextEdit(point annotate.Point) bool {
	if e.tool != annotate.ToolMove && e.tool != annotate.ToolSelect && e.tool != annotate.ToolText {
		return false
	}
	hit := e.doc.Hit(point)
	if e.tool == annotate.ToolText {
		hit = textAt(e.doc, point)
	}
	stroke, ok := e.doc.Stroke(hit)
	if !ok || stroke.Tool != annotate.ToolText {
		return false
	}
	if e.moving {
		e.moving = false
	}
	e.commitTyping()
	e.selected = hit
	e.color = stroke.Color
	e.adoptStroke(stroke)
	e.text.beginReplace(e.host, e.view, stroke, hit, func() {
		e.commitTyping()
		e.canvas.QueueDraw()
		e.status.SetText(editorHint())
	})
	e.refreshSurface()
	e.canvas.QueueDraw()
	e.status.SetText(i18n.T("Edit text, then Enter to save. Escape cancels."))
	return true
}

func (e *editor) refreshActions() {
	if e.undoButton != nil {
		e.undoButton.SetSensitive(e.doc.CanUndo())
	}
	if e.redoButton != nil {
		e.redoButton.SetSensitive(e.doc.CanRedo())
	}
}

func (e *editor) setTool(tool annotate.Tool) {
	if e.tool != tool {
		e.commitTyping()
	}
	e.tool = tool
	e.draft = nil
	if tool != annotate.ToolSelect && tool != annotate.ToolMove {
		e.hideStepPop()
	}
	if e.tools != nil {
		e.tools.activate(tool)
	}
	if e.canvas != nil {
		e.canvas.SetCursorFromName(cursorForTool(tool))
		e.canvas.QueueDraw()
	}
}

func (e *editor) setColorIndex(index int) {
	if index < 0 || index >= len(editorColors) {
		return
	}
	e.color = editorColors[index].color
	if e.colors != nil {
		e.colors.activate(index)
	}
	if e.text.active() {
		e.text.setStyle(e.color, e.width)
		e.canvas.QueueDraw()
		return
	}
	if stroke, ok := e.doc.Stroke(e.selected); ok {
		stroke.Color = e.color
		e.doc.Replace(e.selected, stroke)
		e.refreshSurface()
		e.canvas.QueueDraw()
	}
}

func (e *editor) adoptStroke(stroke annotate.Stroke) {
	e.width = clampStroke(stroke.Width)
	e.stroke.SetValue(e.width)
}

func (e *editor) setWidth(width float64) {
	width = clampStroke(width)
	e.width = width
	if e.canvas != nil {
		e.canvas.QueueDraw()
	}
	e.stroke.SetValue(width)
	if e.draft != nil {
		e.draft.Width = width
		e.canvas.QueueDraw()
	}
	if e.text.active() {
		e.text.setStyle(e.color, width)
		e.canvas.QueueDraw()
		return
	}
	if stroke, ok := e.doc.Stroke(e.selected); ok {
		stroke = strokeWithWidth(stroke, width)
		e.doc.Replace(e.selected, stroke)
		e.refreshSurface()
		e.canvas.QueueDraw()
	}
}

func (e *editor) keyActions() keyActions {
	return keyActions{
		setTool:    e.setTool,
		setColor:   e.setColorIndex,
		nudgeWidth: func(delta float64) { e.setWidth(e.width + delta) },
		nudge:      e.nudgeSelected,
		undo:       e.undo,
		redo:       e.redo,
		delete:     e.deleteSelected,
		duplicate:  e.duplicateSelected,
		save:       e.save,
		escape: func() bool {
			if e.text.active() {
				e.cancelTyping()
				e.status.SetText(editorHint())
				e.canvas.QueueDraw()
				return true
			}
			if e.selected >= 0 {
				e.selected = -1
				e.hideStepPop()
				e.canvas.QueueDraw()
				return true
			}
			return false
		},
	}
}

func (e *editor) nudgeSelected(dx, dy float64) bool {
	if e.selected < 0 {
		return false
	}
	if !e.doc.Move(e.selected, dx, dy) {
		return false
	}
	e.refreshSurface()
	e.maybeShowStepPop(e.selected)
	e.canvas.QueueDraw()
	return true
}

func (e *editor) duplicateSelected() {
	next := e.doc.Duplicate(e.selected)
	if next < 0 {
		return
	}
	e.selected = next
	e.hideStepPop()
	e.refreshSurface()
	e.canvas.QueueDraw()
	e.status.SetText(i18n.T("Duplicated the selected mark."))
}

func (e *editor) commitTyping() {
	if !e.text.active() {
		return
	}
	e.selected = commitTextEdit(e.doc, &e.text, func(selected int) {
		e.selected = selected
		e.refreshSurface()
		e.canvas.QueueDraw()
	})
}

func (e *editor) cancelTyping() {
	if !e.text.active() {
		return
	}
	e.text.finish(func() {
		e.refreshSurface()
		e.canvas.QueueDraw()
	})
}

func (e *editor) deleteSelected() {
	if !e.doc.Remove(e.selected) {
		return
	}
	e.selected = -1
	e.hideStepPop()
	e.refreshSurface()
	e.canvas.QueueDraw()
	e.status.SetText(i18n.T("Removed the selected mark."))
}

func (e *editor) undo() {
	if e.draft != nil {
		e.draft = nil
		e.canvas.QueueDraw()
		return
	}
	if !e.doc.Undo() {
		return
	}
	e.selected = -1
	e.hideStepPop()
	e.refreshSurface()
	e.canvas.QueueDraw()
	e.status.SetText(i18n.T("Undid the last mark."))
}

func (e *editor) redo() {
	if !e.doc.Redo() {
		return
	}
	e.selected = -1
	e.hideStepPop()
	e.refreshSurface()
	e.canvas.QueueDraw()
	e.status.SetText(i18n.T("Redid the last mark."))
}

func (e *editor) nudgeStep(index, delta int) {
	next := e.doc.AdjustStep(index, delta, prefs.Current().RenumberSteps(), prefs.Current().DeleteZeroSteps())
	e.selected = next
	e.refreshSurface()
	e.refreshActions()
	if next < 0 {
		e.hideStepPop()
		e.canvas.QueueDraw()
		return
	}
	e.maybeShowStepPop(next)
	e.canvas.QueueDraw()
}

func (e *editor) maybeShowStepPop(index int) {
	stroke, ok := e.doc.Stroke(index)
	if !ok || stroke.Tool != annotate.ToolStep {
		e.hideStepPop()
		return
	}
	if e.stepPop == nil {
		e.stepPop = newStepNumberPop(e.nudgeStep)
	}
	e.stepPop.present(e.canvas, e.view, stroke, index)
}

func (e *editor) hideStepPop() {
	if e.stepPop != nil {
		e.stepPop.hide()
	}
}

func (e *editor) save() {
	e.commitTyping()
	rendered := e.doc.Render()
	if err := capture.WriteImage(e.path, rendered, capture.FormatForPath(e.path)); err != nil {
		e.status.SetText(i18n.Tf("Could not save: %v", err))
		return
	}
	if e.copyOnSave.Active() {
		if err := copyImageFile(e.path); err != nil {
			e.status.SetText(i18n.Tf("Saved, but clipboard copy failed: %v", err))
			e.parent.afterAnnotation(e.path, false)
			return
		}
		e.status.SetText(i18n.T("Saved and copied to the clipboard."))
		e.parent.afterAnnotation(e.path, true)
		return
	}
	e.status.SetText(i18n.T("Saved annotated capture."))
	e.parent.afterAnnotation(e.path, false)
}
