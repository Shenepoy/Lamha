//go:build linux

package screencast

import "testing"

func TestImageFromBGRxFrame(t *testing.T) {
	image, err := imageFromFrame(rawFrame{
		data:   []byte{10, 20, 30, 0, 40, 50, 60, 0},
		width:  2,
		height: 1,
		stride: 8,
		format: 1,
	})
	if err != nil {
		t.Fatalf("imageFromFrame() error = %v", err)
	}
	if got, want := image.Pix, []byte{30, 20, 10, 255, 60, 50, 40, 255}; string(got) != string(want) {
		t.Fatalf("pixels = %v, want %v", got, want)
	}
}

func TestImageFromRGBAHonorsStride(t *testing.T) {
	image, err := imageFromFrame(rawFrame{
		data:   []byte{1, 2, 3, 4, 9, 9, 9, 9, 5, 6, 7, 8},
		width:  1,
		height: 2,
		stride: 8,
		format: 3,
	})
	if err != nil {
		t.Fatalf("imageFromFrame() error = %v", err)
	}
	if got, want := image.Pix, []byte{1, 2, 3, 4, 5, 6, 7, 8}; string(got) != string(want) {
		t.Fatalf("pixels = %v, want %v", got, want)
	}
}

func TestImageFromFrameRejectsTruncatedData(t *testing.T) {
	if _, err := imageFromFrame(rawFrame{data: make([]byte, 3), width: 1, height: 1, stride: 4, format: 3}); err == nil {
		t.Fatal("imageFromFrame() accepted truncated data")
	}
}
