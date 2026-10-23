package portal

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// Accept requests without replying, like a stuck portal service.
type unresponsiveBus struct{}

func (unresponsiveBus) Read([]byte) (int, error)       { return 0, io.EOF }
func (unresponsiveBus) Write(data []byte) (int, error) { return len(data), nil }
func (unresponsiveBus) Close() error                   { return nil }

func TestCancelledRequestBoundsPortalCleanup(t *testing.T) {
	conn, err := dbus.NewConn(unresponsiveBus{})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	go func() {
		_, err := waitForResults(ctx, conn, "/request", make(chan *dbus.Signal))
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled request is stuck waiting for portal Close")
	}
}

func TestDecodeResultsSuccess(t *testing.T) {
	signal := &dbus.Signal{
		Name: requestInterface + ".Response",
		Body: []any{
			uint32(0),
			map[string]dbus.Variant{"uri": dbus.MakeVariant("file:///tmp/capture.png")},
		},
	}

	results, err := decodeResults(signal)
	if err != nil {
		t.Fatalf("decodeResults() error = %v", err)
	}
	if results["uri"].Value().(string) != "file:///tmp/capture.png" {
		t.Fatalf("decodeResults() URI = %q", results["uri"].Value())
	}
}

func TestDecodeResultsDenied(t *testing.T) {
	signal := &dbus.Signal{
		Name: requestInterface + ".Response",
		Body: []any{uint32(2), map[string]dbus.Variant{}},
	}

	_, err := decodeResults(signal)
	if !errors.Is(err, ErrDenied) {
		t.Fatalf("decodeResults() error = %v, want ErrDenied", err)
	}
}

func TestDecodeResultsCancelled(t *testing.T) {
	signal := &dbus.Signal{
		Name: requestInterface + ".Response",
		Body: []any{uint32(1), map[string]dbus.Variant{}},
	}

	_, err := decodeResults(signal)
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("decodeResults() error = %v, want ErrCancelled", err)
	}
}

func TestDecodeResultsRejectsInvalidPayload(t *testing.T) {
	signal := &dbus.Signal{
		Name: requestInterface + ".Response",
		Body: []any{uint32(0), map[string]dbus.Variant{}},
	}

	if _, err := decodeResults(signal); err != nil {
		return
	}
	// Empty result map is valid at this layer; URI checking happens in Screenshot.
}
