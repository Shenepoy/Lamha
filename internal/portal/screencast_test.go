package portal

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestStreamFromResults(t *testing.T) {
	results := map[string]dbus.Variant{
		"streams": dbus.MakeVariant([]struct {
			NodeID     uint32
			Properties map[string]dbus.Variant
		}{
			{
				NodeID: 42,
				Properties: map[string]dbus.Variant{
					"pipewire-serial": dbus.MakeVariant(uint64(9001)),
				},
			},
		}),
	}

	stream, err := streamFromResults(results)
	if err != nil {
		t.Fatalf("streamFromResults() error = %v", err)
	}
	if stream.NodeID != 42 || stream.PipeWireSerial != 9001 {
		t.Fatalf("stream = %+v", stream)
	}
}

func TestStreamFromResultsDecodesWireShape(t *testing.T) {
	results := map[string]dbus.Variant{
		"streams": dbus.MakeVariant([]interface{}{
			[]interface{}{
				uint32(42),
				map[string]dbus.Variant{
					"pipewire-serial": dbus.MakeVariant(uint64(9001)),
				},
			},
		}),
	}

	stream, err := streamFromResults(results)
	if err != nil {
		t.Fatalf("streamFromResults() wire shape error = %v", err)
	}
	if stream.NodeID != 42 || stream.PipeWireSerial != 9001 {
		t.Fatalf("wire stream = %+v", stream)
	}
}

func TestStreamFromResultsRequiresOneStream(t *testing.T) {
	for _, streams := range []any{
		[]struct {
			NodeID     uint32
			Properties map[string]dbus.Variant
		}{},
		[]struct {
			NodeID     uint32
			Properties map[string]dbus.Variant
		}{{NodeID: 1}, {NodeID: 2}},
	} {
		if _, err := streamFromResults(map[string]dbus.Variant{
			"streams": dbus.MakeVariant(streams),
		}); err == nil {
			t.Fatalf("streamFromResults(%T) succeeded", streams)
		}
	}
}

func TestStreamFromResultsRejectsOverflowingWireNodeID(t *testing.T) {
	if _, err := streamFromResults(map[string]dbus.Variant{
		"streams": dbus.MakeVariant([]interface{}{
			[]interface{}{uint64(1 << 32), map[string]dbus.Variant{}},
		}),
	}); err == nil {
		t.Fatal("streamFromResults accepted an overflowing node ID")
	}
}
