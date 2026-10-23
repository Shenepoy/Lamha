package configfile

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestWritePreservesPreviousReaderSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := []byte(`{"theme":"light","language":"ar"}`)
	if err := Write(path, old); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	updated := []byte(`{"theme":"dark"}`)
	if err := Write(path, updated); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(old))
	n, err := reader.Read(got)
	if err != nil || !bytes.Equal(got[:n], old) {
		t.Fatalf("existing reader saw partial replacement: %q, %v", got[:n], err)
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(current, updated) {
		t.Fatalf("new reader saw %q, %v", current, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files remain: %v, %v", entries, err)
	}
}

func TestFailedRenameCleansStagingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("new")); err == nil {
		t.Fatal("replaced directory with config")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files remain: %v, %v", entries, err)
	}
}
