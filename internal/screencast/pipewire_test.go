//go:build linux

package screencast

import (
	"context"
	"errors"
	"syscall"
	"testing"
)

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

func TestImageFromFrameRejectsOverflow(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	for _, frame := range []rawFrame{
		{width: maxInt/4 + 1, height: 1, stride: 4, format: 3},
		{width: 1, height: maxInt/4 + 2, stride: 4, format: 3},
	} {
		if _, err := imageFromFrame(frame); err == nil {
			t.Error("accepted overflowing frame dimensions")
		}
	}
}

func TestCancelledCaptureClosesRemote(t *testing.T) {
	fds := []int{0, 0}
	if err := syscall.Pipe(fds); err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fds[1])
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := capturePipeWireFrame(ctx, fds[0], 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fds[0], &stat); !errors.Is(err, syscall.EBADF) {
		syscall.Close(fds[0])
		t.Fatalf("remote descriptor left open: %v", err)
	}
}
