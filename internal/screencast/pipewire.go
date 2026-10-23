//go:build linux

// Package screencast contains the Wayland ScreenCast portal and PipeWire
// capture path used for selecting one desktop window.
package screencast

/*
#cgo pkg-config: libpipewire-0.3
#include "pipewire.h"
#include <stdint.h>
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

type rawFrame struct {
	data   []byte
	width  int
	height int
	stride int
	format uint32
}

var (
	frameMu   sync.RWMutex
	frameNext atomic.Uint64
	frames    = make(map[uint64]chan<- rawFrame)
)

// lamhaPipewireFrame is called by the PipeWire process callback. C owns the
// SPA buffer only for the duration of the callback; GoBytes copies it before
// putting the result on a buffered channel, so no C pointer crosses goroutine
// boundaries and the buffer can safely be re-queued immediately afterwards.
//
//export lamhaPipewireFrame
func lamhaPipewireFrame(handle C.uintptr_t, data *C.uint8_t, size C.uint32_t,
	width C.uint32_t, height C.uint32_t, stride C.int32_t, format C.uint32_t) {
	if data == nil || size == 0 || uint64(size) > (1<<31)-1 {
		return
	}
	id := uint64(handle)
	frameMu.RLock()
	channel := frames[id]
	frameMu.RUnlock()
	if channel == nil {
		return
	}

	copyData := C.GoBytes(unsafe.Pointer(data), C.int(size))
	frame := rawFrame{
		data:   copyData,
		width:  int(width),
		height: int(height),
		stride: int(stride),
		format: uint32(format),
	}
	// The capture stops after the first frame. Keeping this non-blocking also
	// prevents a stalled Go consumer from blocking PipeWire's realtime thread.
	select {
	case channel <- frame:
	default:
	}
}

// capturePipeWireFrame connects to the portal-provided PipeWire remote and
// returns the first frame from the selected window as a native Go RGBA image.
func capturePipeWireFrame(ctx context.Context, fd int, nodeID uint32) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
		return nil, err
	}
	if fd < 0 || nodeID == 0 {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
		return nil, errors.New("invalid PipeWire file descriptor or node ID")
	}

	id := frameNext.Add(1)
	channel := make(chan rawFrame, 1)
	frameMu.Lock()
	frames[id] = channel
	frameMu.Unlock()
	defer func() {
		frameMu.Lock()
		delete(frames, id)
		frameMu.Unlock()
	}()

	var errorText [512]byte
	result := C.lamha_pw_capture_one(
		C.int(fd), C.uint32_t(nodeID), C.uintptr_t(id), C.int(30),
		(*C.char)(unsafe.Pointer(&errorText[0])), C.size_t(len(errorText)),
	)
	if result < 0 {
		message := C.GoString((*C.char)(unsafe.Pointer(&errorText[0])))
		if message == "" {
			message = "PipeWire did not provide an error"
		}
		return nil, fmt.Errorf("window capture: %s", message)
	}
	select {
	case frame := <-channel:
		return imageFromFrame(frame)
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
		return nil, errors.New("PipeWire stopped without delivering a frame")
	}
}

func imageFromFrame(frame rawFrame) (*image.RGBA, error) {
	maxInt := int(^uint(0) >> 1)
	if frame.width < 1 || frame.height < 1 || frame.width > maxInt/4 {
		return nil, errors.New("PipeWire returned an invalid image size")
	}
	if frame.stride < frame.width*4 {
		return nil, fmt.Errorf("PipeWire returned an invalid stride %d", frame.stride)
	}
	if frame.height-1 > (maxInt-frame.width*4)/frame.stride {
		return nil, errors.New("PipeWire frame size overflows address space")
	}
	needed := (frame.height-1)*frame.stride + frame.width*4
	if len(frame.data) < needed {
		return nil, fmt.Errorf("PipeWire frame has %d bytes, need %d", len(frame.data), needed)
	}

	image := image.NewRGBA(image.Rect(0, 0, frame.width, frame.height))
	for y := 0; y < frame.height; y++ {
		src := frame.data[y*frame.stride : y*frame.stride+frame.width*4]
		dst := image.Pix[y*image.Stride : y*image.Stride+frame.width*4]
		for x := 0; x < frame.width; x++ {
			s := x * 4
			d := x * 4
			switch frame.format {
			case 1: // SPA_VIDEO_FORMAT_BGRx
				dst[d+0], dst[d+1], dst[d+2], dst[d+3] = src[s+2], src[s+1], src[s+0], 0xff
			case 2: // SPA_VIDEO_FORMAT_BGRA
				dst[d+0], dst[d+1], dst[d+2], dst[d+3] = src[s+2], src[s+1], src[s+0], src[s+3]
			case 3: // SPA_VIDEO_FORMAT_RGBA
				dst[d+0], dst[d+1], dst[d+2], dst[d+3] = src[s+0], src[s+1], src[s+2], src[s+3]
			case 4: // SPA_VIDEO_FORMAT_RGBx
				dst[d+0], dst[d+1], dst[d+2], dst[d+3] = src[s+0], src[s+1], src[s+2], 0xff
			case 5: // SPA_VIDEO_FORMAT_xRGB
				dst[d+0], dst[d+1], dst[d+2], dst[d+3] = src[s+1], src[s+2], src[s+3], 0xff
			case 6: // SPA_VIDEO_FORMAT_ARGB
				dst[d+0], dst[d+1], dst[d+2], dst[d+3] = src[s+1], src[s+2], src[s+3], src[s+0]
			case 7: // SPA_VIDEO_FORMAT_ABGR
				dst[d+0], dst[d+1], dst[d+2], dst[d+3] = src[s+3], src[s+2], src[s+1], src[s+0]
			case 8: // SPA_VIDEO_FORMAT_xBGR
				dst[d+0], dst[d+1], dst[d+2], dst[d+3] = src[s+3], src[s+2], src[s+1], 0xff
			default:
				return nil, fmt.Errorf("unsupported PipeWire pixel format code %d", frame.format)
			}
		}
	}
	return image, nil
}
