package capture

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func BenchmarkSaveImage4K(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 3840, 2160))
	for y := 0; y < 2160; y++ {
		for x := 0; x < 3840; x++ {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*13 + y*7) & 255),
				G: uint8((x*3 + y*17) & 255),
				B: uint8((x*19 + y*5) & 255),
				A: 255,
			})
		}
	}
	store, err := NewStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := store.SaveImage(img); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSaveURI(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "portal image.png")
	contents := []byte("not a real image, but a valid copy test")
	if err := os.WriteFile(source, contents, 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(filepath.Join(directory, "captures"))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.SaveURI(fileURI(source))
	if err != nil {
		t.Fatalf("SaveURI() error = %v", err)
	}
	if filepath.Dir(saved.Path) != store.Directory() {
		t.Fatalf("SaveURI() path directory = %q, want %q", filepath.Dir(saved.Path), store.Directory())
	}
	got, err := os.ReadFile(saved.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(contents) {
		t.Fatalf("SaveURI() contents = %q, want %q", got, contents)
	}
}

func TestSaveImage(t *testing.T) {
	directory := t.TempDir()
	store, err := NewStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	saved, err := store.SaveImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(saved.Path) != store.Directory() {
		t.Fatalf("SaveImage() directory = %q", filepath.Dir(saved.Path))
	}
	if saved.Width != 3 || saved.Height != 3 || saved.Bytes <= 0 {
		t.Fatalf("SaveImage() metadata = %dx%d, %d bytes", saved.Width, saved.Height, saved.Bytes)
	}
	file, err := os.Open(saved.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := png.Decode(file); err != nil {
		t.Fatalf("SaveImage() did not write a PNG: %v", err)
	}
}

func TestSaveImageFormats(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ format, ext, decoded string }{
		{"png", ".png", "png"},
		{"jpeg", ".jpg", "jpeg"},
		{"jxl", ".jxl", "jxl"},
		{"avif", ".avif", "avif"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			// Nonzero bounds exercise conversion of subimages as well.
			img := image.NewNRGBA(image.Rect(0, 0, 32, 32)).SubImage(image.Rect(10, 10, 18, 18)).(*image.NRGBA)
			if tc.format == "jxl" || tc.format == "avif" {
				img.SetNRGBA(12, 12, color.NRGBA{R: 120, G: 60, B: 200, A: 128})
			}
			saved, err := store.SaveImageAs(img, tc.format)
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Ext(saved.Path) != tc.ext || saved.Width != 8 || saved.Height != 8 || saved.Bytes <= 0 {
				t.Fatalf("incorrect saved metadata: %+v", saved)
			}
			file, err := os.Open(saved.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			decoded, format, err := image.Decode(file)
			if err != nil || format != tc.decoded {
				t.Fatalf("decoded %q, error %v", format, err)
			}
			if tc.format == "jpeg" {
				r, g, b, _ := decoded.At(0, 0).RGBA()
				if r < 65000 || g < 65000 || b < 65000 {
					t.Fatal("JPEG transparency was not composited onto white")
				}
			}
			if tc.format == "jxl" || tc.format == "avif" {
				got := color.NRGBAModel.Convert(decoded.At(2, 2)).(color.NRGBA)
				if got.A != 128 {
					t.Fatalf("alpha changed: %+v", got)
				}
				if tc.format == "jxl" && got != img.NRGBAAt(12, 12) {
					t.Fatalf("lossless JXL changed pixel: %+v", got)
				}
			}
			if err := WriteImage(saved.Path, image.NewNRGBA(image.Rect(0, 0, 4, 4)), FormatForPath(saved.Path)); err != nil {
				t.Fatal(err)
			}
			reopened, err := os.Open(saved.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			cfg, format, err := image.DecodeConfig(reopened)
			if err != nil || format != tc.decoded || cfg.Width != 4 {
				t.Fatalf("annotation save changed format: %q, %+v, %v", format, cfg, err)
			}
		})
	}
	items, err := store.List()
	if err != nil || len(items) != 4 {
		t.Fatalf("format saves missing from history: %d, %v", len(items), err)
	}
}

func TestWritePNG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "annotated.png")
	src := []byte("placeholder")
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	if err := WritePNG(path, img); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	decoded, err := png.Decode(file)
	if err != nil {
		t.Fatalf("WritePNG() did not write a PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 2 || decoded.Bounds().Dy() != 2 {
		t.Fatalf("WritePNG() size = %v", decoded.Bounds())
	}
}

func TestListOrdersNewestFirst(t *testing.T) {
	directory := t.TempDir()
	store, err := NewStore(directory)
	if err != nil {
		t.Fatal(err)
	}

	older := filepath.Join(directory, "older.png")
	newer := filepath.Join(directory, "newer.png")
	skipped := filepath.Join(directory, "notes.txt")
	if err := os.WriteFile(older, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newer, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skipped, []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(older, time.Unix(100, 0), time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer, time.Unix(200, 0), time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}

	got, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("List() len = %d, want 2", len(got))
	}
	if filepath.Base(got[0].Path) != "newer.png" || filepath.Base(got[1].Path) != "older.png" {
		t.Fatalf("List() order = %q, %q", got[0].Path, got[1].Path)
	}
}

func TestPathFromFileURI(t *testing.T) {
	path, err := pathFromFileURI("file:///tmp/a%20capture.png")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/tmp/a capture.png" {
		t.Fatalf("pathFromFileURI() = %q", path)
	}

	if _, err := pathFromFileURI("https://example.test/capture.png"); err == nil {
		t.Fatal("pathFromFileURI() accepted a non-file URI")
	}
}

func TestRelativeStoreProducesAbsoluteURI(t *testing.T) {
	t.Chdir(t.TempDir())
	store, err := NewStore("captures")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.SaveImage(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	uri, err := url.Parse(saved.URI)
	if err != nil || !filepath.IsAbs(uri.Path) || uri.Opaque != "" || uri.Host != "" || !filepath.IsAbs(saved.Path) {
		t.Fatalf("invalid capture URI %q: %v", saved.URI, err)
	}
}

func TestListSkipsNonRegularImages(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(store.Directory(), "pipe.png"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("pipe.png", filepath.Join(store.Directory(), "link.png")); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		items, err := store.List()
		if err == nil && len(items) != 0 {
			err = fmt.Errorf("listed %d non-regular files", len(items))
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		fd, err := syscall.Open(filepath.Join(store.Directory(), "pipe.png"), syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			syscall.Close(fd)
		}
		t.Fatal("history blocked opening a FIFO")
	}
}
