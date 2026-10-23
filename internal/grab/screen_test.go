package grab

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunBackendsIsolatesLateWriters(t *testing.T) {
	release := make(chan struct{})
	done := make(chan struct{})
	released := false
	var lateErr error
	defer func() {
		if !released {
			close(release)
		}
		<-done
		if lateErr != nil {
			t.Errorf("late backend write: %v", lateErr)
		}
	}()
	path, err := runBackends(context.Background(), 20*time.Millisecond, []backend{
		{name: "late", grab: func(ctx context.Context, dest string) error {
			<-release
			lateErr = os.WriteFile(dest, []byte("late"), 0o600)
			close(done)
			return lateErr
		}},
		{name: "fallback", grab: func(ctx context.Context, dest string) error {
			return os.WriteFile(dest, []byte("fallback"), 0o600)
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	// Release the timed-out backend after the fallback has finished.
	close(release)
	released = true
	<-done
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "fallback" {
		t.Fatalf("successful capture overwritten by late backend: %q, %v", got, err)
	}
}

func TestRunBackendsRejectsPartialOutput(t *testing.T) {
	path, err := runBackends(context.Background(), time.Second, []backend{
		{name: "partial", grab: func(ctx context.Context, dest string) error {
			if err := os.WriteFile(dest, []byte("partial"), 0o600); err != nil {
				return err
			}
			return errors.New("failed after writing")
		}},
		{name: "empty", grab: func(context.Context, string) error { return nil }},
	})
	if path != "" {
		defer os.Remove(path)
	}
	if err == nil {
		t.Fatal("accepted partial output from a failed backend")
	}
}

func TestLiveFastCaptureTiming(t *testing.T) {
	if os.Getenv("LAMHA_LIVE_CAPTURE") == "" {
		t.Skip("set LAMHA_LIVE_CAPTURE=1 to time the active desktop backend")
	}
	started := time.Now()
	path, err := Fast(context.Background())
	elapsed := time.Since(started)
	if path != "" {
		defer os.Remove(path)
	}
	if elapsed >= 500*time.Millisecond {
		t.Fatalf("Fast() stalled for %s before portal fallback: %v", elapsed, err)
	}
	t.Logf("Fast() completed in %s (result: %v)", elapsed, err)
}

func TestFastBackendsPreferNativeDesktop(t *testing.T) {
	t.Setenv("DESKTOP_SESSION", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	if name := fastBackends()[0].name; name != "GNOME Shell" {
		t.Fatalf("GNOME first backend = %q", name)
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	if name := fastBackends()[0].name; name != "KWin" {
		t.Fatalf("KDE first backend = %q", name)
	}
}

func TestFastBackendsSkipGNOMEScreenshotOnWayland(t *testing.T) {
	t.Setenv("DESKTOP_SESSION", "gnome")
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	for _, candidate := range fastBackends() {
		if candidate.name == "gnome-screenshot" {
			t.Fatal("gnome-screenshot should not delay portal fallback on Wayland")
		}
	}
}

func TestFileNonEmpty(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "empty.png")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if fileNonEmpty(empty) {
		t.Fatal("empty file should be rejected")
	}
	if fileNonEmpty(filepath.Join(t.TempDir(), "missing.png")) {
		t.Fatal("missing file should be rejected")
	}

	full := filepath.Join(t.TempDir(), "full.png")
	if err := os.WriteFile(full, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !fileNonEmpty(full) {
		t.Fatal("non-empty file should be accepted")
	}
}

func TestCopyFile(t *testing.T) {
	source := filepath.Join(t.TempDir(), "src.png")
	dest := filepath.Join(t.TempDir(), "dst.png")
	if err := os.WriteFile(source, []byte("pixels"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(source, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "pixels" {
		t.Fatalf("copyFile() = %q", got)
	}
}
