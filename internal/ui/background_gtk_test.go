package ui

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/godbus/dbus/v5"
	"github.com/lamha-app/lamha/internal/portal"
)

func backgroundTestWindow(t *testing.T) *Window {
	t.Helper()
	if os.Getenv("LAMHA_TEST_TEXT") != "1" {
		t.Skip("requires an isolated GTK display")
	}
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	gtk.Init()
	ensureTypography()
	w := &Window{
		window:        &gtk.ApplicationWindow{Window: *gtk.NewWindow()},
		historyLoaded: true,
		status:        gtk.NewLabel(""), spinner: gtk.NewSpinner(),
		captureArea: gtk.NewButton(), captureWindow: gtk.NewButton(), captureScreen: gtk.NewButton(),
		delay: gtk.NewDropDownFromStrings(delayLabels()),
	}
	t.Cleanup(w.window.Destroy)
	t.Cleanup(func() {
		w.pendingCapture = nil
		if w.captureCancel != nil {
			w.captureCancel()
			deadline := time.Now().Add(time.Second)
			for w.activeCapture != CaptureNone && time.Now().Before(deadline) {
				pumpBackgroundEvents(time.Millisecond)
			}
		}
		for w.overlay != nil {
			w.overlay.dismiss(nil)
		}
		if w.portalHost != nil {
			w.portalHost.Destroy()
		}
	})
	return w
}

func pumpBackgroundEvents(duration time.Duration) {
	until := time.Now().Add(duration)
	for time.Now().Before(until) {
		for events := 0; events < 100 && glib.MainContextDefault().Iteration(false); events++ {
		}
		time.Sleep(time.Millisecond)
	}
}

func TestBackgroundCaptureRequestSurvivesBusySave(t *testing.T) {
	w := backgroundTestWindow(t)
	// A slow encoder is still saving the previous screenshot. A shortcut arriving
	// here must start once saving finishes, without another key press.
	w.delay.SetSelected(4)
	w.setBusy(true, "saving")
	w.StartCapture(CaptureArea)
	w.setBusy(false, "")
	pumpBackgroundEvents(20 * time.Millisecond)
	if w.captureTrace == nil || !w.busy {
		t.Fatal("capture shortcut was discarded while saving; another key press is required")
	}
}

func TestBackgroundCaptureCoalescesRepeatedHotkey(t *testing.T) {
	w := backgroundTestWindow(t)
	w.delay.SetSelected(4)
	w.StartBackgroundCapture(CaptureArea)
	trace := w.captureTrace
	for range 10 {
		w.StartBackgroundCapture(CaptureArea)
	}
	if w.pendingCapture != nil || w.captureTrace != trace || w.busyOperations != 1 {
		t.Fatal("repeating a hotkey during a grab scheduled additional screenshots")
	}
	w.StartBackgroundCapture(CaptureScreen)
	w.StartBackgroundCapture(CaptureArea)
	if w.pendingCapture != nil {
		t.Fatal("switching back to the active mode left an obsolete screenshot queued")
	}
}

func TestBackgroundCaptureKeepsLatestQueuedMode(t *testing.T) {
	w := backgroundTestWindow(t)
	w.delay.SetSelected(4)
	w.setBusy(true, "saving")
	w.StartBackgroundCapture(CaptureArea)
	w.StartBackgroundCapture(CaptureWindow)
	w.StartBackgroundCapture(CaptureScreen)
	w.setBusy(false, "")
	pumpBackgroundEvents(20 * time.Millisecond)
	if w.activeCapture != CaptureScreen || w.pendingCapture != nil || w.busyOperations != 1 {
		t.Fatal("queued hotkeys did not start exactly one capture in the latest requested mode")
	}
}

func TestBackgroundCaptureDoesNotRestoreMappedMain(t *testing.T) {
	w := backgroundTestWindow(t)
	w.Present()
	w.delay.SetSelected(4)
	w.StartBackgroundCapture(CaptureArea)
	if w.captureWindowPlan.restoreMain || w.restoreAfterCapture || !w.captureWindowPlan.hideBeforeGrab {
		t.Fatal("external capture would restore a main window mapped behind another app")
	}
}

func TestHideDuringCaptureDoesNotReopenMain(t *testing.T) {
	w := backgroundTestWindow(t)
	w.Present()
	o := &captureOverlay{parent: w, window: gtk.NewWindow(), restoreMain: true}
	w.pushOverlay(o)
	w.Hide()
	o.close(true)
	if w.IsShown() {
		t.Fatal("closing capture reopened the main window after it was sent to the background")
	}
}

func TestBusyCaptureWaitsForAllOperations(t *testing.T) {
	w := backgroundTestWindow(t)
	w.setBusy(true, "capture")
	w.setBusy(true, "saving an existing overlay")
	w.setBusy(false, "")
	if !w.busy {
		t.Fatal("one completed operation released capture controls while another was still running")
	}
	w.setBusy(false, "")
	if w.busy {
		t.Fatal("capture controls stayed busy after all operations completed")
	}
}

func TestCaptureFocusRetryRespectsTextInput(t *testing.T) {
	w := backgroundTestWindow(t)
	canvas := gtk.NewDrawingArea()
	canvas.SetFocusable(true)
	host := gtk.NewOverlay()
	host.SetChild(canvas)
	win := gtk.NewWindow()
	t.Cleanup(win.Destroy)
	win.SetChild(host)
	o := &captureOverlay{parent: w, window: win, canvas: canvas, host: host, trace: newCaptureTrace()}
	w.pushOverlay(o)
	o.showOnMonitor(400, 300, nil)
	entry := gtk.NewEntry()
	host.AddOverlay(entry)
	o.text.entry = entry
	o.text.draft.active = true
	entry.GrabFocus()
	pumpBackgroundEvents(200 * time.Millisecond)
	focus := win.Focus()
	if focus == nil || (gtk.BaseWidget(focus).Native() != gtk.BaseWidget(entry).Native() && !gtk.BaseWidget(focus).IsAncestor(entry)) {
		t.Fatal("delayed capture focus retry stole the text entry focus")
	}
}

func TestStackedCapturesCloseOnFirstEscape(t *testing.T) {
	w := backgroundTestWindow(t)
	for range 3 {
		win := gtk.NewWindow()
		win.SetDefaultSize(400, 300)
		canvas := gtk.NewDrawingArea()
		canvas.SetFocusable(true)
		host := gtk.NewOverlay()
		host.SetChild(canvas)
		win.SetChild(host)
		o := &captureOverlay{parent: w, window: win, canvas: canvas, host: host, selected: -1}
		w.pushOverlay(o)
		o.bindKeys()
		win.Present()
		canvas.GrabFocus()
	}
	for remaining := 2; remaining >= 0; remaining-- {
		pumpBackgroundEvents(30 * time.Millisecond)
		cmd := exec.Command("python3", filepath.Join("testdata", "text_pointer.py"), "escape")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		deadline := time.Now().Add(2 * time.Second)
		finished := false
		for !finished && time.Now().Before(deadline) {
			pumpBackgroundEvents(time.Millisecond)
			select {
			case err := <-done:
				finished = true
				if err != nil {
					t.Fatalf("Escape injection: %v: %s", err, stderr.String())
				}
			default:
			}
		}
		if !finished {
			_ = cmd.Process.Kill()
			t.Fatal("Escape injection timed out")
		}
		pumpBackgroundEvents(20 * time.Millisecond)
		if len(w.overlays) != remaining {
			t.Fatalf("one Escape left %d overlays, want %d (held=%v)", len(w.overlays), remaining, w.captureActionHeld)
		}
	}
}

type backgroundScreenshotPortal struct {
	conn           *dbus.Conn
	interactive    chan struct{}
	release        chan struct{}
	silentResponse uint32
}

func (p *backgroundScreenshotPortal) Screenshot(_ string, options map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	path := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/test/" + options["handle_token"].Value().(string))
	interactive, _ := options["interactive"].Value().(bool)
	go func() {
		response := p.silentResponse
		if interactive {
			close(p.interactive)
			<-p.release
			response = 1
		}
		_ = p.conn.Emit(path, "org.freedesktop.portal.Request.Response", response, map[string]dbus.Variant{})
	}()
	return path, nil
}

func TestBackgroundPermissionFallbackDoesNotPresentMain(t *testing.T) {
	if os.Getenv("LAMHA_TEST_CAPTURE_PORTAL") != "1" {
		t.Skip("requires an isolated session bus")
	}
	w := backgroundTestWindow(t)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	reply, err := conn.RequestName("org.freedesktop.portal.Desktop", dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("claim isolated portal: %v (%v)", err, reply)
	}
	p := &backgroundScreenshotPortal{conn: conn, interactive: make(chan struct{}), release: make(chan struct{}), silentResponse: 2}
	if err := conn.Export(p, "/org/freedesktop/portal/desktop", "org.freedesktop.portal.Screenshot"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := w.grabSilent(ctx); done <- err }()
	deadline := time.Now().Add(3 * time.Second)
	requested := false
	for !requested && time.Now().Before(deadline) {
		pumpBackgroundEvents(time.Millisecond)
		select {
		case <-p.interactive:
			requested = true
		default:
		}
	}
	if !requested {
		close(p.release)
		t.Fatal("interactive permission request did not start")
	}
	visible := w.IsShown()
	close(p.release)
	for time.Now().Before(deadline) {
		pumpBackgroundEvents(time.Millisecond)
		select {
		case err := <-done:
			if !errors.Is(err, portal.ErrCancelled) {
				t.Fatalf("cancel permission request: %v", err)
			}
			if visible {
				t.Fatal("background permission fallback popped up the main/history window")
			}
			pumpBackgroundEvents(20 * time.Millisecond)
			if w.portalHost != nil && w.portalHost.IsVisible() {
				t.Fatal("permission cancellation left the portal host on screen")
			}
			// Transient errors and timeouts must not escalate into a permission
			// picker. The same portal now returns a non-permission failure.
			p.silentResponse = 3
			p.interactive = make(chan struct{})
			p.release = make(chan struct{})
			go func() { _, err := w.grabSilent(ctx); done <- err }()
			for time.Now().Before(deadline) {
				pumpBackgroundEvents(time.Millisecond)
				select {
				case <-p.interactive:
					close(p.release)
					t.Fatal("a transient portal error opened the permission picker")
				case err := <-done:
					if err == nil {
						t.Fatal("portal failure was ignored")
					}
					if w.IsShown() {
						t.Fatal("transient portal failure showed the main window")
					}
					return
				default:
				}
			}
			t.Fatal("transient portal failure did not finish")
			return
		default:
		}
	}
	t.Fatal("permission cancellation did not finish")
}
