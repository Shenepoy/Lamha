// Package capture persists screenshots returned by the desktop portal.
package capture

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/jpegxl"

	"github.com/lamha-app/lamha/internal/prefs"
)

// SavedCapture identifies a screenshot copied into Lamha's local library.
type SavedCapture struct {
	Path      string
	URI       string
	CreatedAt time.Time
	Width     int
	Height    int
	Bytes     int64
}

// Store owns Lamha's durable capture directory.
type Store struct {
	directory string
}

// NewStore creates a store in directory. If directory is empty, screenshots
// go to Pictures/Screenshots.
func NewStore(directory string) (*Store, error) {
	if directory == "" {
		directory = prefs.DefaultSaveDirectory()
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return nil, fmt.Errorf("resolve capture directory: %w", err)
	}
	directory = absolute
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return nil, fmt.Errorf("create capture directory: %w", err)
	}
	return &Store{directory: directory}, nil
}

// Directory returns the location where Lamha stores successful captures.
func (s *Store) Directory() string {
	return s.directory
}

// SaveURI copies a screenshot returned as a file URI into the capture store.
// Copying matters because a portal may grant access through a short-lived
// document path rather than an ordinary, permanent filesystem location.
func (s *Store) SaveURI(rawURI string) (SavedCapture, error) {
	sourcePath, err := pathFromFileURI(rawURI)
	if err != nil {
		return SavedCapture{}, err
	}

	source, err := os.Open(sourcePath)
	if err != nil {
		return SavedCapture{}, fmt.Errorf("open portal screenshot: %w", err)
	}
	defer source.Close()

	extension := imageExtension(sourcePath)
	createdAt := time.Now()
	name := fmt.Sprintf("Lamha-%s-%s%s", createdAt.Format("20060102-150405"), randomSuffix(), extension)
	destination := filepath.Join(s.directory, name)
	temporary, err := os.CreateTemp(s.directory, ".capture-*.tmp")
	if err != nil {
		return SavedCapture{}, fmt.Errorf("create temporary capture: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	if _, err := io.Copy(temporary, source); err != nil {
		temporary.Close()
		return SavedCapture{}, fmt.Errorf("copy portal screenshot: %w", err)
	}
	if err := temporary.Chmod(0o644); err != nil {
		temporary.Close()
		return SavedCapture{}, fmt.Errorf("set capture permissions: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return SavedCapture{}, fmt.Errorf("finish capture file: %w", err)
	}
	if err := os.Rename(temporaryPath, destination); err != nil {
		return SavedCapture{}, fmt.Errorf("save capture: %w", err)
	}

	return SavedCapture{Path: destination, URI: fileURI(destination), CreatedAt: createdAt}, nil
}

// CopyURIToTemp copies a short-lived portal screenshot into a temporary file
// so Lamha's capture overlay can work after the portal path is revoked.
func CopyURIToTemp(rawURI string) (string, error) {
	sourcePath, err := pathFromFileURI(rawURI)
	if err != nil {
		return "", err
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return "", fmt.Errorf("open portal screenshot: %w", err)
	}
	defer source.Close()

	temporary, err := os.CreateTemp("", "lamha-capture-*.png")
	if err != nil {
		return "", fmt.Errorf("create staging capture: %w", err)
	}
	if _, err := io.Copy(temporary, source); err != nil {
		temporary.Close()
		os.Remove(temporary.Name())
		return "", fmt.Errorf("copy portal screenshot: %w", err)
	}
	if err := temporary.Close(); err != nil {
		os.Remove(temporary.Name())
		return "", fmt.Errorf("finish staging capture: %w", err)
	}
	return temporary.Name(), nil
}

// SaveImage writes img as a PNG in the capture library.
func (s *Store) SaveImage(img image.Image) (SavedCapture, error) {
	return s.SaveImageAs(img, prefs.SaveFormatPNG)
}

// SaveImageAs writes img in the requested format with a matching extension.
func (s *Store) SaveImageAs(img image.Image, format string) (SavedCapture, error) {
	format = prefs.NormalizeSaveFormat(format)
	extension := ".png"
	if format == prefs.SaveFormatJPEG {
		extension = ".jpg"
	} else if format == prefs.SaveFormatJXL || format == prefs.SaveFormatAVIF {
		extension = "." + format
	}
	createdAt := time.Now()
	name := fmt.Sprintf("Lamha-%s-%s%s", createdAt.Format("20060102-150405"), randomSuffix(), extension)
	destination := filepath.Join(s.directory, name)
	if err := WriteImage(destination, img, format); err != nil {
		return SavedCapture{}, err
	}
	bytes := int64(0)
	if info, err := os.Stat(destination); err == nil {
		bytes = info.Size()
	}
	bounds := img.Bounds()
	return SavedCapture{
		Path:      destination,
		URI:       fileURI(destination),
		CreatedAt: createdAt,
		Width:     bounds.Dx(),
		Height:    bounds.Dy(),
		Bytes:     bytes,
	}, nil
}

// WritePNG replaces path with a PNG encoding of img using the same atomic
// write used for portal captures.
func WritePNG(path string, img image.Image) error {
	return WriteImage(path, img, prefs.SaveFormatPNG)
}

// FormatForPath preserves the format when editing existing captures.
// Other captures retain the editor's lossless PNG behavior.
func FormatForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return prefs.SaveFormatJPEG
	case ".jxl":
		return prefs.SaveFormatJXL
	case ".avif":
		return prefs.SaveFormatAVIF
	default:
		return prefs.SaveFormatPNG
	}
}

// WriteImage atomically replaces path with the requested image encoding.
func WriteImage(path string, img image.Image, format string) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("create capture directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".annotate-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary capture: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	if err := encodeImage(temporary, img, format); err != nil {
		temporary.Close()
		return fmt.Errorf("encode annotated capture: %w", err)
	}
	if err := temporary.Chmod(0o644); err != nil {
		temporary.Close()
		return fmt.Errorf("set capture permissions: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("finish capture file: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("save annotated capture: %w", err)
	}
	return nil
}

func encodeImage(out io.Writer, img image.Image, format string) error {
	if format == prefs.SaveFormatJXL || format == prefs.SaveFormatAVIF {
		// Give codecs a tightly packed, zero-origin buffer, including when the
		// selection is a subimage with padding between rows.
		bounds := img.Bounds()
		pixels := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(pixels, pixels.Bounds(), img, bounds.Min, draw.Src)
		if format == prefs.SaveFormatJXL {
			return jpegxl.Encode(out, pixels, jpegxl.Options{Lossless: true, Effort: 3})
		}
		return avif.Encode(out, pixels, avif.Options{Quality: 90, QualityAlpha: 100, Speed: 8, ChromaSubsampling: image.YCbCrSubsampleRatio444})
	}
	if format == prefs.SaveFormatJPEG {
		// JPEG has no alpha channel; composite transparent pixels onto white.
		bounds := img.Bounds()
		flattened := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(flattened, flattened.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(flattened, flattened.Bounds(), img, bounds.Min, draw.Over)
		return jpeg.Encode(out, flattened, &jpeg.Options{Quality: 90})
	}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	return encoder.Encode(out, img)
}

// List returns saved captures, newest first. Temporary files and non-image
// names are ignored so a half-written save cannot appear in history.
func (s *Store) List() ([]SavedCapture, error) {
	entries, err := os.ReadDir(s.directory)
	if err != nil {
		return nil, fmt.Errorf("list captures: %w", err)
	}

	captures := make([]SavedCapture, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !hasKnownImageExt(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		path := filepath.Join(s.directory, entry.Name())
		width, height := probeImageSize(path)
		captures = append(captures, SavedCapture{
			Path:      path,
			URI:       fileURI(path),
			CreatedAt: info.ModTime(),
			Width:     width,
			Height:    height,
			Bytes:     info.Size(),
		})
	}

	sort.Slice(captures, func(i, j int) bool {
		if captures[i].CreatedAt.Equal(captures[j].CreatedAt) {
			return captures[i].Path > captures[j].Path
		}
		return captures[i].CreatedAt.After(captures[j].CreatedAt)
	})
	return captures, nil
}

func probeImageSize(path string) (int, int) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer file.Close()
	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func hasKnownImageExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".jxl", ".avif", ".webp", ".tif", ".tiff":
		return true
	default:
		return false
	}
}

func pathFromFileURI(rawURI string) (string, error) {
	parsed, err := url.Parse(rawURI)
	if err != nil {
		return "", fmt.Errorf("parse portal screenshot URI: %w", err)
	}
	if parsed.Scheme != "file" {
		return "", fmt.Errorf("portal returned unsupported screenshot URI scheme %q", parsed.Scheme)
	}
	if parsed.Host != "" && parsed.Host != "localhost" {
		return "", fmt.Errorf("portal returned non-local screenshot URI host %q", parsed.Host)
	}
	if parsed.Path == "" {
		return "", errors.New("portal returned an empty screenshot path")
	}
	return filepath.FromSlash(parsed.Path), nil
}

func fileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func imageExtension(path string) string {
	switch extension := strings.ToLower(filepath.Ext(path)); extension {
	case ".png", ".jpg", ".jpeg", ".jxl", ".avif", ".webp", ".tif", ".tiff":
		return extension
	default:
		return ".png"
	}
}

func randomSuffix() string {
	bytes := make([]byte, 4)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}
