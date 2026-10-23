package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCopyWithWaylandCLIForwardsMIMEAndBytes(t *testing.T) {
	directory := t.TempDir()
	argsPath := filepath.Join(directory, "args")
	dataPath := filepath.Join(directory, "data")
	commandPath := filepath.Join(directory, "wl-copy")
	command := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$CLIPBOARD_TEST_ARGS\"\nIFS= read -r line\nprintf '%s' \"$line\" > \"$CLIPBOARD_TEST_DATA\"\n"
	if err := os.WriteFile(commandPath, []byte(command), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory)
	t.Setenv("CLIPBOARD_TEST_ARGS", argsPath)
	t.Setenv("CLIPBOARD_TEST_DATA", dataPath)

	const wantMIME = "image/png"
	wantData := []byte("png bytes")
	if err := copyWithWaylandCLI(wantData, wantMIME); err != nil {
		t.Fatalf("copyWithWaylandCLI() error = %v", err)
	}

	args, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(args)), "--type\n"+wantMIME; got != want {
		t.Fatalf("wl-copy args = %q, want %q", got, want)
	}
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(wantData) {
		t.Fatalf("wl-copy data = %q, want %q", data, wantData)
	}
}

func TestCopyWithWaylandCLIMissingCommand(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := copyWithWaylandCLI([]byte("data"), "image/png"); err == nil {
		t.Fatal("copyWithWaylandCLI() error = nil, want missing command error")
	}
}

func TestCopyWithWaylandCLIDoesNotWaitForForkedOwner(t *testing.T) {
	directory := t.TempDir()
	commandPath := filepath.Join(directory, "wl-copy")
	command := "#!/bin/sh\n(sleep 1) &\nexit 0\n"
	if err := os.WriteFile(commandPath, []byte(command), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	started := time.Now()
	if err := copyWithWaylandCLI([]byte("data"), "image/png"); err != nil {
		t.Fatalf("copyWithWaylandCLI() error = %v", err)
	}
	if elapsed := time.Since(started); elapsed >= 500*time.Millisecond {
		t.Fatalf("copyWithWaylandCLI() waited %s for forked owner; want <500ms", elapsed)
	}
}

// Without a GTK display, image copies must fail rather than silently falling
// back to wl-copy and corrupting clipboard history.
func TestImageCopyDoesNotFallBackToCLI(t *testing.T) {
	if os.Getenv("LAMHA_TEST_IMAGE_COPY_CHILD") != "1" {
		command := exec.Command(os.Args[0], "-test.run=^TestImageCopyDoesNotFallBackToCLI$")
		command.Env = append(os.Environ(), "LAMHA_TEST_IMAGE_COPY_CHILD=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("isolated clipboard test: %v\n%s", err, output)
		}
		return
	}
	directory := t.TempDir()
	marker := filepath.Join(directory, "called")
	command := "#!/bin/sh\nprintf called > \"$CLIPBOARD_TEST_CALLED\"\n"
	if err := os.WriteFile(filepath.Join(directory, "wl-copy"), []byte(command), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("CLIPBOARD_TEST_CALLED", marker)
	imagePath := filepath.Join(directory, "capture.png")
	if err := os.WriteFile(imagePath, []byte("test image"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, copyImage := range []func(string) error{copyImageFileForCapture, copyImageFile} {
		if err := copyImage(imagePath); err == nil {
			t.Fatal("expected error without a GTK display")
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("image copy invoked wl-copy")
	}
}
