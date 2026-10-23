package typography

import (
	"bytes"
	"os"
	"testing"
)

func TestMaterializeFontRepairsCorruptCache(t *testing.T) {
	data, err := bundledFonts.ReadFile("fonts/NotoSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	path, err := materializeFont(directory, "regular.ttf", data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("truncated font"), 0600); err != nil {
		t.Fatal(err)
	}
	repaired, err := materializeFont(directory, "regular.ttf", data)
	if err != nil || repaired != path {
		t.Fatalf("repair path=%q, error=%v", repaired, err)
	}
	contents, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(contents, data) {
		t.Fatal("corrupt font cache was not repaired")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatal("font extraction left temporary files")
	}
}
