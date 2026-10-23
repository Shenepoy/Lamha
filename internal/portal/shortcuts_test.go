package portal

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestShortcutActivationBelongsToSession(t *testing.T) {
	session := dbus.ObjectPath("/org/freedesktop/portal/desktop/session/lamha")
	shortcuts := []Shortcut{{ID: ShortcutArea}}
	for _, tc := range []struct {
		name string
		body []any
		want string
	}{
		{"own session", []any{session, ShortcutArea, uint64(1)}, ShortcutArea},
		{"another app", []any{dbus.ObjectPath("/other/session"), ShortcutArea, uint64(1)}, ""},
		{"unknown shortcut", []any{session, "other-action", uint64(1)}, ""},
		{"missing session", []any{ShortcutArea}, ""},
		{"wrong session type", []any{string(session), ShortcutArea}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			dispatchShortcutActivation(&dbus.Signal{Name: shortcutsInterface + ".Activated", Body: tc.body}, session, shortcuts, func(id string) { got = id })
			if got != tc.want {
				t.Fatalf("activated %q, want %q", got, tc.want)
			}
		})
	}
}

func TestObjectPathOfRejectsInvalidPaths(t *testing.T) {
	for _, path := range []any{"", "relative", "/invalid-path", dbus.ObjectPath(""), dbus.ObjectPath("/invalid-path")} {
		if _, err := objectPathOf(map[string]dbus.Variant{"session_handle": dbus.MakeVariant(path)}, "session_handle"); err == nil {
			t.Errorf("accepted invalid session path %q", path)
		}
	}
}
