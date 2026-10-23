package ui

import (
	"math"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/diamondburned/gotk4/pkg/pango"

	"github.com/lamha-app/lamha/internal/annotate"
	"github.com/lamha-app/lamha/internal/i18n"
	"github.com/lamha-app/lamha/internal/typography"
)

type textDraft struct {
	active bool
	pos    annotate.Point
	text   string
	color  annotate.Color
	width  float64
}

type textInput struct {
	draft   textDraft
	entry   *gtk.Entry
	host    *gtk.Overlay
	replace int
	view    annotate.View
}

func (t *textInput) active() bool {
	return t != nil && t.draft.active
}

func (t *textInput) begin(host *gtk.Overlay, view annotate.View, pos annotate.Point, color annotate.Color, width float64, onCommit func()) {
	t.start(host, view, pos, color, width, "", -1, onCommit)
}

func (t *textInput) beginReplace(host *gtk.Overlay, view annotate.View, stroke annotate.Stroke, index int, onCommit func()) {
	t.start(host, view, annotate.Point{X: stroke.X1 + annotate.MeasureText(stroke.Text, stroke.Width).Width/2, Y: stroke.Y1}, stroke.Color, stroke.Width, stroke.Text, index, onCommit)
}

func (t *textInput) start(host *gtk.Overlay, view annotate.View, pos annotate.Point, color annotate.Color, width float64, text string, replace int, onCommit func()) {
	if t == nil || host == nil {
		return
	}
	t.cancel()
	t.draft = textDraft{active: true, pos: pos, color: color, width: width, text: text}
	t.replace = replace
	t.host = host
	typography.Ensure()
	t.entry = gtk.NewEntry()
	typography.ConfigureAnnotationContext(t.entry.PangoContext())
	if child := t.entry.FirstChild(); child != nil {
		typography.ConfigureAnnotationContext(gtk.BaseWidget(child).PangoContext())
	}
	t.view = view
	t.entry.SetPlaceholderText(i18n.T("Type here…"))
	// Size is controlled by the canvas rather than the desktop font
	// character count, so large Arabic glyphs keep a usable editing field.
	t.entry.SetWidthChars(1)
	t.entry.SetMaxWidthChars(1)
	t.entry.AddCSSClass("lamha-text-entry")
	t.entry.AddCSSClass("osd")
	t.entry.SetHAlign(gtk.AlignStart)
	t.entry.SetVAlign(gtk.AlignStart)
	// Canvas coordinates are always left-to-right. GTK still shapes Arabic
	// and mixed-direction text normally inside this field.
	t.entry.SetDirection(gtk.TextDirLTR)
	t.entry.SetAlignment(0.5)
	t.entry.ConnectChanged(func() {
		if t.entry != nil {
			t.draft.text = t.entry.Text()
			t.relayout(t.view)
		}
	})
	t.entry.ConnectActivate(func() {
		if onCommit != nil {
			onCommit()
		}
	})
	host.AddOverlay(t.entry)
	host.SetMeasureOverlay(t.entry, false)
	host.SetClipOverlay(t.entry, true)
	if text != "" {
		t.entry.SetText(text)
		t.entry.SelectRegion(0, -1)
	}
	t.relayout(view)
	t.bindMoveGesture()
	t.entry.GrabFocus()
}

// setStyle keeps active editing in sync with wheel/toolbar changes. The draft
// is committed as one edit; cancelling must leave the original mark intact.
func (t *textInput) setStyle(color annotate.Color, width float64) {
	if !t.active() {
		return
	}
	t.draft.color, t.draft.width = color, width
	t.relayout(t.view)
}

func (t *textInput) relayout(view annotate.View) {
	if !t.active() || t.entry == nil || t.host == nil {
		return
	}
	t.view = view
	// Keep dark ink readable while editing on the OSD background.
	color := t.draft.color
	t.entry.RemoveCSSClass("lamha-text-entry-light")
	if 0.2126*float64(color.R)+0.7152*float64(color.G)+0.0722*float64(color.B) < 115 {
		t.entry.AddCSSClass("lamha-text-entry-light")
	}
	canvasW := int(math.Round(float64(view.ImageW)*view.Scale + 2*view.OffsetX))
	canvasH := int(math.Round(float64(view.ImageH)*view.Scale + 2*view.OffsetY))
	if canvasW < 1 {
		canvasW = max(1, t.host.AllocatedWidth())
	}
	if canvasH < 1 {
		canvasH = max(1, t.host.AllocatedHeight())
	}
	const edge = 8
	availableW, availableH := max(1, canvasW-2*edge), max(1, canvasH-2*edge)
	t.entry.SetMarginStart(0)
	t.entry.SetMarginTop(0)
	t.entry.SetSizeRequest(-1, -1)
	size := annotationEntrySize(t.entry, t.draft.width, view.Scale)
	applyFont := func() {
		attributes := pango.NewAttrList()
		attributes.Insert(pango.NewAttrFamily(typography.Family))
		attributes.Insert(pango.NewAttrWeight(pango.WeightBold))
		attributes.Insert(pango.NewAttrSizeAbsolute(int(math.Round(size * pango.SCALE))))
		color := t.draft.color
		attributes.Insert(pango.NewAttrForeground(uint16(color.R)*257, uint16(color.G)*257, uint16(color.B)*257))
		t.entry.SetAttributes(attributes)
	}
	applyFont()
	_, height, _, baseline := t.entry.Measure(gtk.OrientationVertical, -1)
	wx, wy := view.ToWidget(t.draft.pos.X, t.draft.pos.Y)
	// The field and saved label share a fixed horizontal center. Width
	// changes happen in this layout pass, without later frame corrections.
	span := max(24, int(2*math.Min(wx-edge, float64(canvasW-edge)-wx)))
	span = min(span, availableW)
	minimumWidth, _, _, _ := t.entry.Measure(gtk.OrientationHorizontal, -1)
	// Near an edge, let GTK scroll the text instead of shrinking the font to
	// fit a symmetric field around the anchor. Only the canvas limits size.
	for attempt := 0; (height > availableH || minimumWidth > availableW) && attempt < 3; attempt++ {
		factor := math.Min(float64(max(1, availableH-20))/float64(max(1, height)), float64(max(1, availableW-24))/float64(max(1, minimumWidth)))
		size = math.Max(1, size*factor)
		applyFont()
		_, height, _, baseline = t.entry.Measure(gtk.OrientationVertical, -1)
		minimumWidth, _, _, _ = t.entry.Measure(gtk.OrientationHorizontal, -1)
	}
	span = min(availableW, max(span, minimumWidth))
	layout := t.entry.CreatePangoLayout(t.draft.text)
	layout.SetAttributes(t.entry.Attributes())
	ink, logical := layout.PixelExtents()
	textWidth := max(ink.X()+ink.Width(), logical.X()+logical.Width()) - min(ink.X(), logical.X())
	width := min(span, max(minimumWidth, max(80, textWidth+28)))
	height = min(height, availableH)
	t.entry.SetSizeRequest(width, height)
	x := max(0, min(int(math.Round(wx-float64(width)/2)), canvasW-width))
	// Native GTK reports the actual baseline including theme padding.
	// Align that baseline with the annotation, rather than guessing padding.
	if baseline < 0 {
		baseline = height / 2
	}
	y := int(math.Round(wy + float64(layout.Baseline())/pango.SCALE - float64(baseline)))
	y = max(0, min(y, canvasH-height))
	t.entry.SetMarginStart(x)
	t.entry.SetMarginTop(y)
}

func annotationEntrySize(_ *gtk.Entry, width, scale float64) float64 {
	// Annotation text follows image zoom, including when smaller than UI text.
	return math.Max(1, annotate.TextSize(width)*scale)
}

func (t *textInput) cancel() { t.finish(nil) }

// Finalize model/preview state while the native editor still covers the
// canvas. Only remove it once the replacement frame has been prepared.
func (t *textInput) finish(beforeHide func()) {
	if t == nil {
		return
	}
	t.draft.active = false
	if beforeHide != nil {
		beforeHide()
	}
	t.hideEntry()
	t.draft = textDraft{}
	t.replace = -1
}

func (t *textInput) hideEntry() {
	if t == nil || t.entry == nil {
		return
	}
	entry, host := t.entry, t.host
	// Unmapping can emit focus/IME changes. Those callbacks must not resize
	// or reposition the editor while it is being removed.
	t.entry, t.host = nil, nil
	if host != nil {
		host.RemoveOverlay(entry)
		if child := host.Child(); child != nil {
			gtk.BaseWidget(child).GrabFocus()
		}
	}
}

func (t *textInput) pendingStroke() *annotate.Stroke {
	if !t.active() {
		return nil
	}
	if t.entry != nil {
		t.draft.text = t.entry.Text()
	}
	if t.draft.text == "" {
		return nil
	}
	stroke := t.draft.stroke()
	return &stroke
}

func (t *textInput) commit() *annotate.Stroke {
	stroke := t.pendingStroke()
	t.cancel()
	return stroke
}

func applyTextCommit(doc *annotate.Document, input *textInput) int {
	return commitTextEdit(doc, input, nil)
}

func commitTextEdit(doc *annotate.Document, input *textInput, present func(int)) int {
	if !input.active() {
		return -1
	}
	stroke, replace := input.pendingStroke(), input.replace
	selected := -1
	if replace >= 0 {
		if stroke == nil {
			doc.Remove(replace)
		} else {
			doc.Replace(replace, *stroke)
			selected = replace
		}
	} else if stroke != nil {
		doc.Add(*stroke)
		selected = doc.Len() - 1
	}
	input.finish(func() {
		if present != nil {
			present(selected)
		}
	})
	return selected
}

func (t *textDraft) stroke() annotate.Stroke {
	return annotate.Stroke{
		Tool:  annotate.ToolText,
		Color: t.color,
		Width: t.width,
		X1:    t.pos.X - annotate.MeasureText(t.text, t.width).Width/2,
		Y1:    t.pos.Y,
		Text:  t.text,
	}
}

func cursorForTool(tool annotate.Tool) string {
	switch tool {
	case annotate.ToolPen, annotate.ToolMagicErase:
		return "none"
	case annotate.ToolMove:
		return "grab"
	case annotate.ToolText:
		return "text"
	default:
		return "crosshair"
	}
}

func toolPlacesOnClick(tool annotate.Tool) bool {
	return tool == annotate.ToolStep || tool == annotate.ToolText
}
