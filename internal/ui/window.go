// Package ui provides Lamha's GTK4 desktop interface.
package ui

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdkwayland/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	glibv2 "github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/diamondburned/gotk4/pkg/pango"

	"github.com/lamha-app/lamha/internal/brand"
	"github.com/lamha-app/lamha/internal/capture"
	"github.com/lamha-app/lamha/internal/i18n"
	"github.com/lamha-app/lamha/internal/portal"
	"github.com/lamha-app/lamha/internal/prefs"
)

// Window is Lamha's main application window.
type Window struct {
	window              *gtk.ApplicationWindow
	store               *capture.Store
	preview             *gtk.Picture
	previewCancel       func()
	previewStack        *gtk.Stack
	status              *gtk.Label
	spinner             *gtk.Spinner
	delay               *gtk.DropDown
	history             *gtk.ListBox
	historyItems        []capture.SavedCapture
	historyLoaded       bool
	historyRowCleanups  []func()
	captureArea         *gtk.Button
	captureWindow       *gtk.Button
	captureScreen       *gtk.Button
	copyButton          *gtk.Button
	annotateBtn         *gtk.Button
	openButton          *gtk.Button
	menuBtn             *gtk.MenuButton
	delayLabel          *gtk.Label
	recentTitle         *gtk.Label
	historyPlaceholder  *gtk.Label
	emptyPreview        *gtk.Label
	settingsWin         *gtk.Window
	aboutWin            *gtk.Window
	crashNotice         *gtk.Window
	crashNoticeFinish   func(clear bool)
	lastCapture         *capture.SavedCapture
	menuTarget          *capture.SavedCapture
	editor              *editor
	overlay             *captureOverlay
	overlays            []*captureOverlay
	captureActionHeld   bool
	portalHost          *gtk.Window
	busy                bool
	busyOperations      int
	activeCapture       CaptureMode
	pendingCapture      *captureRequest
	captureDrainPending bool
	captureCancel       context.CancelFunc
	restoreAfterCapture bool
	shortcuts           *gtk.Window
	historyMenu         *gtk.PopoverMenu
	exportedHandle      string
	exportedTop         *gdkwayland.WaylandToplevel
	captureTrace        *captureTrace
	captureWindowPlan   captureWindowPlan
}

// New builds Lamha's main window and its local capture store.
func New(application *gtk.Application) (*Window, error) {
	ensureTypography()
	store, err := capture.NewStore(prefs.Current().SaveDirectory())
	if err != nil {
		return nil, err
	}

	w := &Window{
		window: gtk.NewApplicationWindow(application),
		store:  store,
	}
	applyAppDirection()
	applyTheme(prefs.Current().Theme())
	brand.ApplyIconTheme()
	w.build()
	return w, nil
}

// Present makes the main window visible.
func (w *Window) Present() {
	if !w.historyLoaded {
		selectPath := ""
		if w.lastCapture != nil {
			selectPath = w.lastCapture.Path
		}
		w.refreshHistory(selectPath)
	}
	w.window.Present()
}

// Hide sends Lamha to the background indicator.
func (w *Window) Hide() {
	w.suppressCaptureRestore()
	w.parkTransientWindows()
	w.dismissCrashNotice()
	w.window.SetVisible(false)
	if w.history != nil {
		w.historyLoaded = false
		w.historyItems = nil
		w.clearHistoryRows()
		w.clearPreviewPicture()
	}
}

func (w *Window) suppressCaptureRestore() {
	w.restoreAfterCapture = false
	w.captureWindowPlan.restoreMain = false
	for _, overlay := range w.overlays {
		overlay.restoreMain = false
	}
}

func (w *Window) parkTransientWindows() {
	for _, win := range []*gtk.Window{w.settingsWin, w.shortcuts, w.aboutWin} {
		if win == nil {
			continue
		}
		win.SetModal(false)
		win.SetVisible(false)
	}
}

// IsShown reports whether the main window is on screen.
func (w *Window) IsShown() bool {
	return w.window.IsVisible()
}

// Notify shows a desktop notification when the window is hidden.
func (w *Window) Notify(title, body string) {
	note := gio.NewNotification(title)
	note.SetBody(body)
	note.SetIcon(gio.NewThemedIcon(brand.Name))
	note.SetDefaultAction("app.show")
	if app := w.window.Application(); app != nil {
		app.SendNotification("lamha", note)
	}
}

// StartCapture begins a capture without forcing the main window open.
func (w *Window) StartCapture(mode CaptureMode) {
	w.requestCapture(captureRequest{mode: mode})
}

// StartBackgroundCapture handles shortcuts, tray actions and CLI requests.
// Finishing these captures returns to the desktop even if the main window was
// still mapped behind another app or minimized.
func (w *Window) StartBackgroundCapture(mode CaptureMode) {
	w.requestCapture(captureRequest{mode: mode, background: true})
}

func (w *Window) requestCapture(request captureRequest) {
	mode := request.mode
	if mode == CaptureNone {
		w.Present()
		return
	}
	// A pending crash report is shown in a modal window. Close that window
	// before starting a capture so it cannot retain the input grab while the
	// fullscreen capture overlay is mapped.
	w.dismissCrashNotice()
	w.startCapture(request)
}

func (w *Window) build() {
	w.window.SetTitle("Lamha")
	applyDirection(&w.window.Widget)
	w.window.SetDefaultSize(1040, 680)
	w.window.SetIconName(brand.Name)
	w.window.SetHideOnClose(true)
	w.window.ConnectCloseRequest(func() bool {
		if w.overlay != nil {
			w.overlay.close(true)
			return true
		}
		w.Hide()
		return true
	})

	w.installWindowActions()

	header := gtk.NewHeaderBar()
	header.SetShowTitleButtons(true)

	modes := gtk.NewBox(gtk.OrientationHorizontal, 0)
	modes.SetCSSClasses([]string{"linked"})
	modes.SetHAlign(gtk.AlignCenter)
	w.captureArea = gtk.NewButtonWithLabel(i18n.T("Area"))
	w.captureArea.SetTooltipText(i18n.T("Freeze the screen, then select and mark up an area in Lamha"))
	w.captureArea.ConnectClicked(func() { w.StartCapture(CaptureArea) })
	modes.Append(w.captureArea)
	w.captureWindow = gtk.NewButtonWithLabel(i18n.T("Window"))
	w.captureWindow.SetTooltipText(i18n.T("Click a window on the desktop, then mark it up in Lamha"))
	w.captureWindow.ConnectClicked(func() { w.StartCapture(CaptureWindow) })
	modes.Append(w.captureWindow)
	w.captureScreen = gtk.NewButtonWithLabel(i18n.T("Screen"))
	w.captureScreen.SetTooltipText(i18n.T("Freeze the screen, then mark it up in Lamha"))
	w.captureScreen.ConnectClicked(func() { w.StartCapture(CaptureScreen) })
	modes.Append(w.captureScreen)
	header.SetTitleWidget(modes)

	statusRow := gtk.NewBox(gtk.OrientationHorizontal, 8)
	statusRow.SetVAlign(gtk.AlignCenter)
	w.spinner = gtk.NewSpinner()
	statusRow.Append(w.spinner)
	w.status = gtk.NewLabel(i18n.T("Ready to capture."))
	alignStart(w.status)
	w.status.SetEllipsize(pango.EllipsizeEnd)
	w.status.SetCSSClasses([]string{"dim-label", "dimmed"})
	statusRow.Append(w.status)
	header.PackStart(statusRow)

	w.menuBtn = gtk.NewMenuButton()
	w.menuBtn.SetIconName("open-menu-symbolic")
	w.menuBtn.SetTooltipText(i18n.T("Main menu"))
	w.menuBtn.SetPrimary(true)
	w.menuBtn.SetHasFrame(false)
	w.menuBtn.SetMenuModel(w.primaryMenu())
	header.PackEnd(w.menuBtn)

	delayBox := gtk.NewBox(gtk.OrientationHorizontal, 6)
	delayBox.SetVAlign(gtk.AlignCenter)
	w.delayLabel = gtk.NewLabel(i18n.T("Delay"))
	w.delayLabel.SetCSSClasses([]string{"dim-label", "dimmed"})
	delayBox.Append(w.delayLabel)
	w.delay = gtk.NewDropDownFromStrings(delayLabels())
	w.delay.SetSelected(0)
	w.delay.SetTooltipText(i18n.T("Wait before capture so menus and hover states can appear"))
	delayBox.Append(w.delay)
	header.PackEnd(delayBox)
	w.window.SetTitlebar(header)

	root := gtk.NewBox(gtk.OrientationVertical, 8)
	root.SetMarginTop(12)
	root.SetMarginBottom(12)
	root.SetMarginStart(12)
	root.SetMarginEnd(12)

	paned := gtk.NewPaned(gtk.OrientationHorizontal)
	paned.SetHExpand(true)
	paned.SetVExpand(true)
	paned.SetResizeStartChild(false)
	paned.SetStartChild(w.buildHistoryPane())
	paned.SetEndChild(w.buildPreviewPane())
	root.Append(paned)

	w.window.SetChild(root)
}

func (w *Window) installWindowActions() {
	add := func(name string, fn func()) {
		action := gio.NewSimpleAction(name, nil)
		action.ConnectActivate(func(*glibv2.Variant) { fn() })
		w.window.AddAction(action)
	}
	add("shortcuts", w.openShortcutSettings)
	add("settings", w.openSettings)
	add("about", w.openAbout)
	add("open-folder", w.openCaptureFolder)
	add("annotate-capture", w.annotateSelected)
	add("copy-image", w.copyLatest)
	add("copy-capture", w.copyContextImage)
	add("copy-path", w.copySelectedPath)
	add("copy-name", w.copySelectedName)
	add("open-capture", w.openSelectedFile)
	add("delete-capture", w.deleteSelected)
	add("quit", func() {
		if app := w.window.Application(); app != nil {
			app.Quit()
		}
	})
}

func (w *Window) primaryMenu() gio.MenuModeller {
	app := gio.NewMenu()
	app.Append(i18n.T("Keyboard shortcuts"), "win.shortcuts")
	app.Append(i18n.T("Settings"), "win.settings")
	app.Append(i18n.T("About Me"), "win.about")
	app.Append(i18n.T("Open captures folder"), "win.open-folder")

	quit := gio.NewMenu()
	quit.Append(i18n.T("Quit"), "win.quit")

	menu := gio.NewMenu()
	menu.AppendSection("", app)
	menu.AppendSection("", quit)
	return menu
}

func (w *Window) buildHistoryPane() gtk.Widgetter {
	column := gtk.NewBox(gtk.OrientationVertical, 8)

	w.recentTitle = gtk.NewLabel(i18n.T("Recent"))
	alignStart(w.recentTitle)
	w.recentTitle.SetCSSClasses([]string{"title-4", "heading"})
	column.Append(w.recentTitle)

	scroll := gtk.NewScrolledWindow()
	scroll.SetPolicy(gtk.PolicyAutomatic, gtk.PolicyAutomatic)
	scroll.SetMinContentWidth(280)
	scroll.SetSizeRequest(280, 320)
	scroll.SetHasFrame(true)
	scroll.SetHExpand(true)
	scroll.SetVExpand(true)

	w.history = gtk.NewListBox()
	w.history.SetSelectionMode(gtk.SelectionSingle)
	w.history.SetShowSeparators(false)
	w.history.SetCSSClasses([]string{"navigation-sidebar"})
	w.historyPlaceholder = gtk.NewLabel(i18n.T("No captures yet"))
	w.historyPlaceholder.SetCSSClasses([]string{"dim-label", "dimmed"})
	w.historyPlaceholder.SetWrap(true)
	w.historyPlaceholder.SetJustify(gtk.JustifyCenter)
	w.history.SetPlaceholder(&w.historyPlaceholder.Widget)
	w.history.ConnectRowSelected(w.historySelected)
	scroll.SetChild(w.history)
	column.Append(scroll)
	column.SetMarginEnd(16)
	return column
}

func (w *Window) buildPreviewPane() gtk.Widgetter {
	column := gtk.NewBox(gtk.OrientationVertical, 0)
	column.SetHExpand(true)
	column.SetVExpand(true)
	column.SetMarginStart(16)

	w.preview = gtk.NewPicture()
	w.preview.SetHExpand(true)
	w.preview.SetVExpand(true)
	w.preview.SetCanShrink(true)
	w.preview.SetContentFit(gtk.ContentFitContain)
	w.preview.SetSizeRequest(480, 320)

	w.emptyPreview = gtk.NewLabel(i18n.T("Select a capture to preview it."))
	w.emptyPreview.SetCSSClasses([]string{"dim-label", "dimmed"})
	w.emptyPreview.SetWrap(true)
	w.emptyPreview.SetHAlign(gtk.AlignCenter)
	w.emptyPreview.SetVAlign(gtk.AlignCenter)
	w.emptyPreview.SetJustify(gtk.JustifyCenter)

	w.previewStack = gtk.NewStack()
	w.previewStack.SetHExpand(true)
	w.previewStack.SetVExpand(true)
	w.previewStack.AddCSSClass("view")
	w.previewStack.AddNamed(w.emptyPreview, "empty")
	w.previewStack.AddNamed(w.preview, "image")
	w.previewStack.SetVisibleChildName("empty")
	w.attachPreviewMenu()
	column.Append(w.previewStack)

	bar := gtk.NewActionBar()
	w.copyButton = gtk.NewButtonWithLabel(i18n.T("Copy image"))
	w.copyButton.SetCSSClasses([]string{"suggested-action"})
	w.copyButton.SetSensitive(false)
	w.copyButton.ConnectClicked(w.copyLatest)
	bar.PackStart(w.copyButton)
	w.annotateBtn = gtk.NewButtonWithLabel(i18n.T("Annotate"))
	w.annotateBtn.SetSensitive(false)
	w.annotateBtn.SetTooltipText(i18n.T("Open the markup tools on this capture"))
	w.annotateBtn.ConnectClicked(func() {
		if w.lastCapture != nil {
			w.openEditor(w.lastCapture.Path)
		}
	})
	bar.PackStart(w.annotateBtn)
	w.openButton = gtk.NewButtonWithLabel(i18n.T("Open captures folder"))
	w.openButton.ConnectClicked(w.openCaptureFolder)
	bar.PackEnd(w.openButton)
	column.Append(bar)
	return column
}

func (w *Window) startCapture(request captureRequest) {
	mode := request.mode
	if request.background {
		w.suppressCaptureRestore()
	}
	if w.busy {
		// Key repeat during a grab must not create a second overlay. A request
		// during saving (or for another mode) gets one pending slot, with the
		// latest mode winning, so it never requires a second press.
		if w.activeCapture == mode {
			w.pendingCapture = nil
			log.Printf("capture request coalesced: mode=%d grab already in progress", mode)
			return
		}
		w.pendingCapture = &request
		log.Printf("capture request queued: mode=%d background=%v", mode, request.background)
		return
	}
	w.pendingCapture = nil
	w.activeCapture = mode

	w.parkTransientWindows()
	delay := delayFromIndex(w.delay.Selected())
	w.captureWindowPlan = captureWindowPlanFor(w.window.IsVisible())
	if request.background {
		w.captureWindowPlan.restoreMain = false
	}
	if w.overlay != nil {
		// Keep the existing capture visible in the next screenshot.
		w.captureWindowPlan.hideBeforeGrab = false
		w.captureWindowPlan.restoreMain = false
	}
	w.restoreAfterCapture = w.captureWindowPlan.restoreMain
	w.captureTrace = newCaptureTrace()
	w.setBusy(true, i18n.T("Capturing screen…"))
	mon := monitorRect(w.window)
	w.captureTrace.log("start", "mode=%d visible=%v mapped=%v delay=%s monitor=%v",
		mode, w.window.IsVisible(), w.window.Mapped(), delay, !mon.Empty())

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	w.captureCancel = cancel
	if mode == CaptureWindow {
		go func() {
			defer cancel()
			w.startWindowCapture(ctx, delay, mon)
		}()
		return
	}

	go func() {
		defer cancel()

		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				w.captureFailed(ctx.Err())
				return
			}
			timer.Stop()
		}
		if w.captureWindowPlan.hideBeforeGrab {
			w.hideForCapture()
		}

		w.captureTrace.log("grab", "begin")
		staging, err := w.grabSilent(ctx)
		glib.IdleAdd(func() {
			w.finishCaptureGrab()
			if err != nil {
				if w.captureTrace != nil {
					w.captureTrace.log("grab", "failed: %v", err)
				}
				w.failCapture(err)
				return
			}
			if w.captureTrace != nil {
				w.captureTrace.log("grab", "ok staging=%s", staging)
			}
			w.openCaptureOverlay(mode, staging, nil)
		})
	}()
}

func (w *Window) captureFailed(err error) {
	glib.IdleAdd(func() {
		w.finishCaptureGrab()
		w.failCapture(err)
	})
}

func (w *Window) finishCaptureGrab() {
	w.activeCapture = CaptureNone
	w.captureCancel = nil
	w.setBusy(false, "")
}

func (w *Window) setBusy(busy bool, message string) {
	if busy {
		w.busyOperations++
	} else if w.busyOperations > 0 {
		w.busyOperations--
	}
	busy = w.busyOperations > 0
	w.busy = busy
	w.captureArea.SetSensitive(!busy)
	w.captureWindow.SetSensitive(!busy)
	w.captureScreen.SetSensitive(!busy)
	w.delay.SetSensitive(!busy)
	if busy {
		w.spinner.Start()
		if message != "" {
			w.status.SetText(message)
		}
		return
	}
	w.spinner.Stop()
	if w.pendingCapture != nil && !w.captureDrainPending {
		w.captureDrainPending = true
		// Complete the current overlay/error/save callback before starting the
		// next request, so the next grab sees the final window state.
		glib.IdleAdd(func() {
			w.captureDrainPending = false
			if w.busy || w.pendingCapture == nil {
				return
			}
			request := *w.pendingCapture
			w.pendingCapture = nil
			w.requestCapture(request)
		})
	}
}

func (w *Window) failCapture(err error) {
	message := i18n.Tf("Could not capture: %v", err)
	switch {
	case errors.Is(err, portal.ErrCancelled), errors.Is(err, errCaptureCancelled):
		message = i18n.T("Capture cancelled.")
	case errors.Is(err, portal.ErrDenied):
		message = i18n.T("GNOME denied the screenshot. Allow Lamha in the system dialog, or Settings → Privacy → Screen, then try again.")
	case errors.Is(err, context.DeadlineExceeded):
		message = i18n.T("Capture timed out. Please try again.")
	}
	w.status.SetText(message)
	if w.overlay != nil {
		w.overlay.window.Present()
		return
	}
	if w.restoreAfterCapture {
		w.Present()
		return
	}
	w.Notify("Lamha", message)
}

func (w *Window) showCapture(saved capture.SavedCapture, message string) {
	w.lastCapture = &saved
	if w.historyLoaded {
		if w.previewCancel != nil {
			w.previewCancel()
		}
		w.previewCancel = loadCapturePicture(w.preview, saved.Path, false)
		w.previewStack.SetVisibleChildName("image")
	}
	w.copyButton.SetSensitive(true)
	w.annotateBtn.SetSensitive(true)
	if message != "" {
		w.status.SetText(message)
	}
}

func (w *Window) showEmptyPreview() {
	w.lastCapture = nil
	w.clearPreviewPicture()
	w.previewStack.SetVisibleChildName("empty")
	w.copyButton.SetSensitive(false)
	w.annotateBtn.SetSensitive(false)
}

func (w *Window) clearPreviewPicture() {
	if w.previewCancel != nil {
		w.previewCancel()
		w.previewCancel = nil
	}
	w.preview.SetFile(nil)
	w.preview.SetPaintable(nil)
}

func (w *Window) afterAnnotation(path string, copied bool) {
	saved := capture.SavedCapture{Path: path, URI: fileURI(path)}
	if w.lastCapture != nil && w.lastCapture.Path == path {
		saved = *w.lastCapture
	}
	message := i18n.Tf("Saved %s", path)
	if copied {
		message = i18n.Tf("Saved %s and copied it to the clipboard.", path)
	}
	if w.historyLoaded {
		w.status.SetText(message)
		w.refreshHistory(path)
	} else {
		w.showCapture(saved, message)
	}
}

func (w *Window) refreshHistory(selectPath string) {
	items, err := w.store.List()
	if err != nil {
		w.status.SetText(i18n.Tf("Could not load capture history: %v", err))
		return
	}
	w.historyLoaded = true

	w.historyItems = items
	w.clearHistoryRows()
	for _, item := range items {
		w.history.Append(w.newHistoryRow(item))
	}

	if len(items) == 0 {
		w.showEmptyPreview()
		return
	}

	index := 0
	if selectPath != "" {
		for i, item := range items {
			if item.Path == selectPath {
				index = i
				break
			}
		}
	}
	if row := w.history.RowAtIndex(index); row != nil {
		w.history.SelectRow(row)
	}
}

func (w *Window) clearHistoryRows() {
	for _, cleanup := range w.historyRowCleanups {
		cleanup()
	}
	w.historyRowCleanups = nil
	w.history.RemoveAll()
}

func (w *Window) prependHistory(saved capture.SavedCapture) {
	if !w.historyLoaded {
		return
	}
	w.historyItems = append(w.historyItems, capture.SavedCapture{})
	copy(w.historyItems[1:], w.historyItems[:len(w.historyItems)-1])
	w.historyItems[0] = saved
	row := w.newHistoryRow(saved)
	w.history.Insert(row, 0)
	w.history.SelectRow(row)
}

func (w *Window) historySelected(row *gtk.ListBoxRow) {
	if !w.historyLoaded {
		return
	}
	if row == nil {
		w.showEmptyPreview()
		return
	}
	index := row.Index()
	if index < 0 || index >= len(w.historyItems) {
		return
	}
	saved := w.historyItems[index]
	w.showCapture(saved, "")
}

func (w *Window) copyLatest() {
	if w.lastCapture == nil {
		return
	}
	if err := copyImageFile(w.lastCapture.Path); err != nil {
		w.status.SetText(i18n.Tf("Could not copy image: %v", err))
		return
	}
	w.status.SetText(i18n.T("Image copied to clipboard."))
}

func (w *Window) openCaptureFolder() {
	if err := gio.AppInfoLaunchDefaultForURI(fileURI(w.store.Directory()), nil); err != nil {
		w.status.SetText(i18n.Tf("Could not open captures folder: %v", err))
	}
}

func fileURI(path string) string {
	// gio.File produces an RFC-compliant URI and handles spaces correctly.
	return gio.NewFileForPath(path).URI()
}
