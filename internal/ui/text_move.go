package ui

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>
#include <stdint.h>

extern int lamha_text_pointer(uintptr_t handle, int phase, double x, double y);
extern void lamha_text_pointer_destroy(uintptr_t handle);

// Read native surface coordinates before GtkText's selection gestures.
static gboolean lamha_text_event(GtkEventControllerLegacy *controller,
                                GdkEvent *event, gpointer data) {
    int phase;
    switch (gdk_event_get_event_type(event)) {
    case GDK_BUTTON_PRESS:
        if (gdk_button_event_get_button(event) != GDK_BUTTON_PRIMARY) return FALSE;
        phase = 0; break;
    case GDK_MOTION_NOTIFY:
        phase = (gdk_event_get_modifier_state(event) & GDK_BUTTON1_MASK) ? 1 : 2;
        break;
    case GDK_BUTTON_RELEASE:
        if (gdk_button_event_get_button(event) != GDK_BUTTON_PRIMARY) return FALSE;
        phase = 2; break;
    default: return FALSE;
    }
    double x, y;
    if (!gdk_event_get_position(event, &x, &y)) return FALSE;
    return lamha_text_pointer((uintptr_t)data, phase, x, y);
}
static void lamha_text_event_destroy(gpointer data, GClosure *closure) {
    lamha_text_pointer_destroy((uintptr_t)data);
}
static void lamha_bind_text_move(uintptr_t widget, uintptr_t handle) {
    GtkEventController *controller = gtk_event_controller_legacy_new();
    gtk_event_controller_set_propagation_phase(controller, GTK_PHASE_CAPTURE);
    g_signal_connect_data(controller, "event", G_CALLBACK(lamha_text_event),
        (gpointer)handle, lamha_text_event_destroy, 0);
    gtk_widget_add_controller((GtkWidget *)widget, controller);
}
*/
import "C"

import (
	"math"
	"runtime/cgo"
	"time"

	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/lamha-app/lamha/internal/annotate"
)

//export lamha_text_pointer
func lamha_text_pointer(handle C.uintptr_t, phase C.int, x, y C.double) C.int {
	callback := cgo.Handle(handle).Value().(func(int, float64, float64) bool)
	if callback(int(phase), float64(x), float64(y)) {
		return 1
	}
	return 0
}

//export lamha_text_pointer_destroy
func lamha_text_pointer_destroy(handle C.uintptr_t) { cgo.Handle(handle).Delete() }

// Clicks keep native caret/selection behavior. Holding before moving drags
// the draft; intercept only that motion so GtkText cannot start text DND.
func (t *textInput) bindMoveGesture() {
	native := coreglib.BaseObject(t.entry).Native()
	var pressed time.Time
	var anchor annotate.Point
	var originX, originY float64
	var armed, held bool
	callback := func(phase int, x, y float64) bool {
		if !t.active() || t.entry == nil || coreglib.BaseObject(t.entry).Native() != native {
			return false
		}
		switch phase {
		case 0:
			pressed = time.Now()
			anchor = t.draft.pos
			originX, originY = x, y
			armed = true
			held = false
		case 1:
			if !armed {
				return false
			}
			if !held && time.Since(pressed) < 400*time.Millisecond {
				if math.Hypot(x-originX, y-originY) > 4 {
					armed = false
				}
				return false
			}
			if !held && math.Hypot(x-originX, y-originY) < 4 {
				return false
			}
			held = true
			t.entry.SetCursorFromName("grabbing")
			scale := t.view.Scale
			if scale <= 0 {
				scale = 1
			}
			t.draft.pos.X = anchor.X + (x-originX)/scale
			t.draft.pos.Y = anchor.Y + (y-originY)/scale
			t.relayout(t.view)
			return true
		case 2:
			armed = false
			held = false
			t.entry.SetCursorFromName("text")
		}
		return false
	}
	handle := cgo.NewHandle(callback)
	C.lamha_bind_text_move(C.uintptr_t(native), C.uintptr_t(handle))
}
