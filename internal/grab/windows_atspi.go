package grab

import (
	"context"
	"fmt"
	"image"
	"strings"

	"github.com/godbus/dbus/v5"
)

type atspiRef struct {
	Dest string
	Path dbus.ObjectPath
}

func listATSPI(ctx context.Context) ([]WindowFrame, error) {
	session, err := dbus.SessionBus()
	if err != nil {
		return nil, err
	}
	var addr string
	if err := session.Object("org.a11y.Bus", "/org/a11y/bus").CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&addr); err != nil {
		return nil, fmt.Errorf("AT-SPI bus: %w", err)
	}
	conn, err := dbus.Dial(addr)
	if err != nil {
		return nil, fmt.Errorf("AT-SPI dial: %w", err)
	}
	defer conn.Close()
	if err := conn.Auth(nil); err != nil {
		return nil, fmt.Errorf("AT-SPI auth: %w", err)
	}
	if err := conn.Hello(); err != nil {
		return nil, fmt.Errorf("AT-SPI hello: %w", err)
	}

	root := atspiRef{Dest: "org.a11y.atspi.Registry", Path: "/org/a11y/atspi/accessible/root"}
	apps, err := atspiChildren(conn, root)
	if err != nil {
		return nil, err
	}
	var out []WindowFrame
	for _, app := range apps {
		if ctx.Err() != nil {
			break
		}
		kids, err := atspiChildren(conn, app)
		if err != nil {
			continue
		}
		for _, child := range kids {
			role := strings.ToLower(atspiRoleName(conn, child))
			if !atspiWindowRole(role) {
				continue
			}
			bounds, ok := atspiExtents(conn, child)
			if !ok {
				continue
			}
			out = append(out, WindowFrame{
				Title:   atspiName(conn, child),
				Class:   atspiName(conn, app) + " " + role,
				Bounds:  bounds,
				Focused: atspiIsFocused(conn, child),
			})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("AT-SPI found no window frames")
	}
	return out, nil
}

func atspiWindowRole(role string) bool {
	switch role {
	case "frame", "window", "dialog", "alert", "alert dialog", "file chooser", "color chooser":
		return true
	default:
		return false
	}
}

func atspiChildren(conn *dbus.Conn, ref atspiRef) ([]atspiRef, error) {
	obj := conn.Object(ref.Dest, ref.Path)
	var kids []struct {
		Dest string
		Path dbus.ObjectPath
	}
	if err := obj.Call("org.a11y.atspi.Accessible.GetChildren", 0).Store(&kids); err == nil {
		out := make([]atspiRef, 0, len(kids))
		for _, kid := range kids {
			out = append(out, atspiRef{Dest: kid.Dest, Path: kid.Path})
		}
		return out, nil
	}
	var n int32
	if err := obj.Call("org.a11y.atspi.Accessible.GetChildCount", 0).Store(&n); err != nil {
		return nil, err
	}
	out := make([]atspiRef, 0, n)
	for i := int32(0); i < n; i++ {
		var dest string
		var path dbus.ObjectPath
		if err := obj.Call("org.a11y.atspi.Accessible.GetChildAtIndex", 0, i).Store(&dest, &path); err != nil {
			continue
		}
		out = append(out, atspiRef{Dest: dest, Path: path})
	}
	return out, nil
}

func atspiRoleName(conn *dbus.Conn, ref atspiRef) string {
	var role string
	_ = conn.Object(ref.Dest, ref.Path).Call("org.a11y.atspi.Accessible.GetRoleName", 0).Store(&role)
	return role
}

func atspiName(conn *dbus.Conn, ref atspiRef) string {
	var value dbus.Variant
	// Name is an AT-SPI property, not a GetName method. Some AT-SPI
	// implementations tolerate the latter, but GNOME's registry does not;
	// reading the property also keeps titles available for filtering and logs.
	if err := conn.Object(ref.Dest, ref.Path).Call(
		"org.freedesktop.DBus.Properties.Get", 0,
		"org.a11y.atspi.Accessible", "Name",
	).Store(&value); err != nil {
		return ""
	}
	name, _ := value.Value().(string)
	return name
}

const (
	atspiStateActive  = 1
	// ATK_STATE_FOCUSED is the eleventh state (the first state is INVALID),
	// so its zero-based bit index is 10. Bit 12 is ICONIFIED.
	atspiStateFocused = 10
)

func atspiIsFocused(conn *dbus.Conn, ref atspiRef) bool {
	var states []uint32
	if err := conn.Object(ref.Dest, ref.Path).Call("org.a11y.atspi.Accessible.GetState", 0).Store(&states); err != nil {
		return false
	}
	return atspiStateHas(states, atspiStateActive) || atspiStateHas(states, atspiStateFocused)
}

func atspiStateHas(states []uint32, bit uint32) bool {
	idx := bit / 32
	if int(idx) >= len(states) {
		return false
	}
	return states[idx]&(1<<(bit%32)) != 0
}

func atspiExtents(conn *dbus.Conn, ref atspiRef) (image.Rectangle, bool) {
	var extents struct {
		X      int32
		Y      int32
		Width  int32
		Height int32
	}
	// GetExtents takes exactly one argument: the coordinate type. The previous
	// extra argument made every GNOME AT-SPI extent request fail, leaving the
	// cursor picker with no windows to hit-test.
	err := conn.Object(ref.Dest, ref.Path).Call(
		"org.a11y.atspi.Component.GetExtents", 0, uint32(0),
	).Store(&extents)
	if err != nil || extents.Width < 1 || extents.Height < 1 {
		return image.Rectangle{}, false
	}
	return image.Rect(int(extents.X), int(extents.Y), int(extents.X+extents.Width), int(extents.Y+extents.Height)), true
}
