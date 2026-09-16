//go:build linux

// Command window-capture is a minimal standalone example of Lamha's
// Wayland-native window capture path. The portal presents the compositor's
// picker, then PipeWire supplies the selected window pixels.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lamha-app/lamha/internal/screencast"
)

func main() {
	output := "window_capture.png"
	if len(os.Args) > 1 && os.Args[1] != "" {
		output = os.Args[1]
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	if err := screencast.CaptureWindowToFile(ctx, "", output); err != nil {
		fmt.Fprintf(os.Stderr, "window capture failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("saved %s\n", output)
}
