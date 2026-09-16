package ui

import (
	"log"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/lamha-app/lamha/internal/brand"
	"github.com/lamha-app/lamha/internal/crash"
	"github.com/lamha-app/lamha/internal/i18n"
)

// ShowCrashNotice explains an unexpected previous exit and offers explicit
// actions for reviewing or reporting the local diagnostics.
func (w *Window) ShowCrashNotice(report crash.Report, reviewed func()) {
	if w == nil || w.window == nil || report.Text == "" || w.crashNotice != nil {
		return
	}

	win := gtk.NewWindow()
	if app := w.window.Application(); app != nil {
		win.SetApplication(app)
	}
	win.SetTitle(i18n.T("Lamha crash report"))
	win.SetIconName(brand.Name)
	applyDirection(&win.Widget)
	win.SetTransientFor(&w.window.Window)
	win.SetModal(true)
	// Keep the width comfortable for the report path, but let GTK calculate the
	// height from the content. A fixed height leaves a large empty area when
	// translations or shorter reports need less space.
	win.SetDefaultSize(560, -1)

	closed := false
	var finish func(clear bool)
	finish = func(clear bool) {
		if closed {
			return
		}
		closed = true
		if w.crashNotice == win {
			w.crashNotice = nil
			w.crashNoticeFinish = nil
		}
		if clear && reviewed != nil {
			reviewed()
		}
		win.Destroy()
	}
	win.ConnectCloseRequest(func() bool {
		finish(true)
		return true
	})
	w.crashNotice = win
	w.crashNoticeFinish = finish

	root := gtk.NewBox(gtk.OrientationVertical, 12)
	root.SetMarginTop(24)
	root.SetMarginBottom(24)
	root.SetMarginStart(24)
	root.SetMarginEnd(24)

	heading := gtk.NewLabel(i18n.T("Lamha stopped unexpectedly"))
	heading.SetCSSClasses([]string{"title-3", "heading"})
	alignStart(heading)
	root.Append(heading)

	detail := gtk.NewLabel(i18n.T("Lamha detected that its previous process did not shut down normally. The report below is kept locally until you review it."))
	detail.SetWrap(true)
	detail.SetMaxWidthChars(72)
	alignStart(detail)
	root.Append(detail)

	pathTitle := gtk.NewLabel(i18n.T("Report saved at:"))
	pathTitle.SetCSSClasses([]string{"dim-label", "dimmed"})
	alignStart(pathTitle)
	root.Append(pathTitle)

	pathRow := gtk.NewBox(gtk.OrientationHorizontal, 8)
	pathRow.SetHExpand(true)
	pathEntry := gtk.NewEntry()
	pathEntry.SetText(report.Path)
	pathEntry.SetEditable(false)
	pathEntry.SetHExpand(true)
	pathEntry.SetTooltipText(report.Path)
	// File-system paths are always left-to-right, even in the Arabic UI.
	pathEntry.SetDirection(gtk.TextDirLTR)
	pathEntry.SetAlignment(0)
	pathEntry.SetCSSClasses([]string{"monospace"})
	pathRow.Append(pathEntry)

	copyPath := gtk.NewButtonWithLabel(i18n.T("Copy report path"))
	copyPath.SetTooltipText(report.Path)
	copyPath.ConnectClicked(func() {
		if err := copyText(report.Path); err != nil {
			log.Printf("could not copy crash report path: %v", err)
			w.status.SetText(i18n.Tf("Could not copy report path: %v", err))
			return
		}
		w.status.SetText(i18n.T("Report path copied to the clipboard."))
	})
	pathRow.Append(copyPath)
	root.Append(pathRow)

	privacy := gtk.NewLabel(i18n.T("Review the report before sharing. It may contain file paths and other details from the app log."))
	privacy.SetWrap(true)
	privacy.SetMaxWidthChars(72)
	privacy.SetCSSClasses([]string{"dim-label", "dimmed"})
	alignStart(privacy)
	root.Append(privacy)

	actions := gtk.NewBox(gtk.OrientationHorizontal, 8)
	// Align the action group against the physical right edge. GTK's
	// AlignEnd is direction-aware, so an RTL action box would otherwise land
	// on the left. Keep the button labels themselves in the application locale.
	actions.SetDirection(gtk.TextDirLTR)
	actions.SetHAlign(gtk.AlignEnd)

	open := gtk.NewButtonWithLabel(i18n.T("Open report"))
	open.ConnectClicked(func() {
		if err := gio.AppInfoLaunchDefaultForURI(fileURI(report.Path), nil); err != nil {
			log.Printf("could not open crash report: %v", err)
			w.status.SetText(i18n.Tf("Could not open crash report: %v", err))
		}
	})
	copy := gtk.NewButtonWithLabel(i18n.T("Copy report"))
	copy.ConnectClicked(func() {
		if err := copyText(report.Text); err != nil {
			log.Printf("could not copy crash report: %v", err)
			w.status.SetText(i18n.Tf("Could not copy crash report: %v", err))
			return
		}
		w.status.SetText(i18n.T("Crash report copied to the clipboard."))
		finish(true)
	})
	reportButton := gtk.NewButtonWithLabel(i18n.T("Report on GitHub"))
	reportButton.SetCSSClasses([]string{"suggested-action"})
	reportButton.ConnectClicked(func() {
		issueURL := crash.IssueURL(brand.IssuesURL, report)
		if issueURL == "" {
			w.status.SetText(i18n.T("Could not create a GitHub issue link."))
			return
		}
		if err := gio.AppInfoLaunchDefaultForURI(issueURL, nil); err != nil {
			log.Printf("could not open GitHub issue form: %v", err)
			w.status.SetText(i18n.Tf("Could not open GitHub issue form: %v", err))
			return
		}
		finish(true)
	})
	dismiss := gtk.NewButtonWithLabel(i18n.T("Dismiss"))
	dismiss.ConnectClicked(func() { finish(true) })
	for _, button := range []*gtk.Button{open, copy, reportButton, dismiss} {
		applyDirection(&button.Widget)
	}
	// Keep the least disruptive action first and the GitHub action last; the
	// action group is deliberately LTR so the order is stable in Arabic too.
	actions.Append(dismiss)
	actions.Append(open)
	actions.Append(copy)
	actions.Append(reportButton)
	root.Append(actions)

	win.SetChild(root)
	win.Present()
}

// dismissCrashNotice closes the optional crash report dialog without marking
// the report reviewed. Capture is an explicit user action, so it must be able
// to proceed even when the notice is still open; the report remains on disk
// and will be offered again on the next launch.
func (w *Window) dismissCrashNotice() {
	if w == nil {
		return
	}
	if finish := w.crashNoticeFinish; finish != nil {
		finish(false)
		return
	}
	if w.crashNotice != nil {
		w.crashNotice.Destroy()
		w.crashNotice = nil
	}
}
