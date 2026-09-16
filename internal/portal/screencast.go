package portal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

const screenCastInterface = "org.freedesktop.portal.ScreenCast"

const (
	// ScreenCast source type bits from the XDG Desktop Portal API.
	screenCastSourceMonitor uint32 = 1
	screenCastSourceWindow  uint32 = 2
)

// ScreenCastStream describes one stream returned by ScreenCast.Start.
//
// A single-source request uses multiple=false, so a successful response must
// contain exactly one stream. The properties are retained because newer
// portal versions expose a stable pipewire-serial there; NodeID remains the
// compatibility target required by older portal implementations.
type ScreenCastStream struct {
	NodeID         uint32
	PipeWireSerial uint64
	Properties     map[string]dbus.Variant
}

// ScreenCastSession keeps the portal session alive while a PipeWire client
// consumes the remote. Close it after the first frame has been copied.
type ScreenCastSession struct {
	Stream         ScreenCastStream
	PipeWireRemote dbus.UnixFD
	sessionPath    dbus.ObjectPath
}

// Close releases the portal session. It is safe to call more than once.
func (s *ScreenCastSession) Close() {
	if s == nil || s.sessionPath == "" {
		return
	}
	closeSession(s.sessionPath)
	s.sessionPath = ""
}

// ScreenCastWindow opens a consented ScreenCast session restricted to
// application windows, starts the native picker, and returns the selected
// stream's PipeWire remote file descriptor.
//
// The returned file descriptor is owned by the caller. PipeWire's
// pw_context_connect_fd takes ownership and closes it when that connection is
// torn down, so callers must not close it after passing it to PipeWire.
func (c *Client) ScreenCastWindow(ctx context.Context, parentWindow string) (ScreenCastSession, error) {
	return c.screenCast(ctx, parentWindow, screenCastSourceWindow, "window")
}

// ScreenCastMonitor opens a consented ScreenCast session restricted to one
// monitor. It is used by Lamha's cursor-based window picker: the portal grants
// one monitor stream, then Lamha's overlay lets the user point at a window and
// crops that frame locally. The portal still owns the consent UI.
func (c *Client) ScreenCastMonitor(ctx context.Context, parentWindow string) (ScreenCastSession, error) {
	return c.screenCast(ctx, parentWindow, screenCastSourceMonitor, "monitor")
}

func (c *Client) screenCast(ctx context.Context, parentWindow string, sourceType uint32, sourceName string) (ScreenCastSession, error) {
	conn, err := c.connect()
	if err != nil {
		return ScreenCastSession{}, fmt.Errorf("connect to session bus: %w", err)
	}
	if !conn.SupportsUnixFDs() {
		return ScreenCastSession{}, errors.New("session bus does not support Unix file descriptors")
	}

	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)

	match := []dbus.MatchOption{
		dbus.WithMatchInterface(requestInterface),
		dbus.WithMatchMember("Response"),
	}
	if err := conn.AddMatchSignalContext(ctx, match...); err != nil {
		return ScreenCastSession{}, fmt.Errorf("subscribe to screencast response: %w", err)
	}
	defer func() { _ = conn.RemoveMatchSignal(match...) }()

	object := conn.Object(desktopService, desktopPath)
	createOptions := map[string]dbus.Variant{
		"handle_token":         dbus.MakeVariant(newHandleToken()),
		"session_handle_token": dbus.MakeVariant(newHandleToken()),
	}

	var requestPath dbus.ObjectPath
	call := object.CallWithContext(ctx, screenCastInterface+".CreateSession", 0, createOptions)
	if err := call.Store(&requestPath); err != nil {
		return ScreenCastSession{}, fmt.Errorf("create screencast session: %w", err)
	}
	results, err := waitForResults(ctx, conn, requestPath, signals)
	if err != nil {
		return ScreenCastSession{}, fmt.Errorf("create screencast session: %w", err)
	}
	sessionPath, err := objectPathOf(results, "session_handle")
	if err != nil {
		return ScreenCastSession{}, err
	}
	closeOnError := true
	defer func() {
		if closeOnError {
			closeSession(sessionPath)
		}
	}()

	// The source type is always explicit. Window capture uses types=2, while
	// cursor-based picking requests one monitor (types=1) and performs the
	// final window hit-test in Lamha's own overlay.
	selectOptions := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(newHandleToken()),
		"types":        dbus.MakeVariant(sourceType),
		"multiple":     dbus.MakeVariant(false),
	}
	call = object.CallWithContext(ctx, screenCastInterface+".SelectSources", 0, sessionPath, selectOptions)
	if err := call.Store(&requestPath); err != nil {
		return ScreenCastSession{}, fmt.Errorf("select %s source: %w", sourceName, err)
	}
	if _, err := waitForResults(ctx, conn, requestPath, signals); err != nil {
		return ScreenCastSession{}, fmt.Errorf("select %s source: %w", sourceName, err)
	}

	startOptions := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(newHandleToken()),
	}
	call = object.CallWithContext(ctx, screenCastInterface+".Start", 0, sessionPath, parentWindow, startOptions)
	if err := call.Store(&requestPath); err != nil {
		return ScreenCastSession{}, fmt.Errorf("start %s screencast: %w", sourceName, err)
	}
	results, err = waitForResults(ctx, conn, requestPath, signals)
	if err != nil {
		return ScreenCastSession{}, fmt.Errorf("start %s screencast: %w", sourceName, err)
	}
	stream, err := streamFromResults(results)
	if err != nil {
		return ScreenCastSession{}, err
	}

	var remote dbus.UnixFD
	call = object.CallWithContext(ctx, screenCastInterface+".OpenPipeWireRemote", 0, sessionPath, map[string]dbus.Variant{})
	if err := call.Store(&remote); err != nil {
		return ScreenCastSession{}, fmt.Errorf("open PipeWire remote: %w", err)
	}
	if remote < 0 {
		return ScreenCastSession{}, fmt.Errorf("portal returned invalid PipeWire file descriptor %d", remote)
	}

	closeOnError = false
	return ScreenCastSession{Stream: stream, PipeWireRemote: remote, sessionPath: sessionPath}, nil
}

func closeSession(sessionPath dbus.ObjectPath) {
	if sessionPath == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := dbus.SessionBus()
	if err != nil {
		return
	}
	_ = conn.Object(desktopService, sessionPath).CallWithContext(ctx, "org.freedesktop.portal.Session.Close", 0).Err
}

func streamFromResults(results map[string]dbus.Variant) (ScreenCastStream, error) {
	value, ok := results["streams"]
	if !ok {
		return ScreenCastStream{}, errors.New("portal response did not include screencast streams")
	}

	var entries []struct {
		NodeID     uint32
		Properties map[string]dbus.Variant
	}
	if err := value.Store(&entries); err != nil {
		// godbus normally decodes a(ua{sv}) directly into the struct above, but
		// some versions expose the same wire value as []interface{}{[]interface{}
		// {node, properties}}. Accept both representations because portal
		// backends and test doubles do not all use the same decoder path.
		entries, err = decodeWireStreams(value.Value())
		if err != nil {
			return ScreenCastStream{}, fmt.Errorf("decode screencast streams: %w", err)
		}
	}
	if len(entries) != 1 {
		return ScreenCastStream{}, fmt.Errorf("portal returned %d streams for a single-source request", len(entries))
	}
	if entries[0].NodeID == 0 {
		return ScreenCastStream{}, errors.New("portal returned an invalid PipeWire node ID")
	}

	stream := ScreenCastStream{
		NodeID:     entries[0].NodeID,
		Properties: entries[0].Properties,
	}
	if serial, ok := entries[0].Properties["pipewire-serial"]; ok {
		switch value := serial.Value().(type) {
		case uint64:
			stream.PipeWireSerial = value
		case uint32:
			stream.PipeWireSerial = uint64(value)
		}
	}
	return stream, nil
}

func decodeWireStreams(value interface{}) ([]struct {
	NodeID     uint32
	Properties map[string]dbus.Variant
}, error) {
	raw, ok := value.([]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected streams value %T", value)
	}
	entries := make([]struct {
		NodeID     uint32
		Properties map[string]dbus.Variant
	}, 0, len(raw))
	for index, item := range raw {
		pair, ok := item.([]interface{})
		if !ok || len(pair) != 2 {
			return nil, fmt.Errorf("stream %d has unexpected shape %T", index, item)
		}
		nodeID, ok := uint32Value(pair[0])
		if !ok {
			return nil, fmt.Errorf("stream %d has invalid node ID %T", index, pair[0])
		}
		properties, ok := pair[1].(map[string]dbus.Variant)
		if !ok {
			return nil, fmt.Errorf("stream %d has invalid properties %T", index, pair[1])
		}
		entries = append(entries, struct {
			NodeID     uint32
			Properties map[string]dbus.Variant
		}{NodeID: nodeID, Properties: properties})
	}
	return entries, nil
}

func uint32Value(value interface{}) (uint32, bool) {
	const maxUint32 = uint64(^uint32(0))
	switch number := value.(type) {
	case uint32:
		return number, true
	case uint64:
		return uint32(number), number <= maxUint32
	case uint:
		return uint32(number), uint64(number) <= maxUint32
	case int32:
		return uint32(number), number >= 0
	case int64:
		return uint32(number), number >= 0 && uint64(number) <= maxUint32
	case int:
		return uint32(number), number >= 0 && uint64(number) <= maxUint32
	default:
		return 0, false
	}
}
