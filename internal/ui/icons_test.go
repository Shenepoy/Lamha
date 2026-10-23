package ui

import (
	"strings"
	"testing"
)

func TestToolSVGsRender(t *testing.T) {
	files, err := toolIconFiles.ReadDir("tool-icons")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(file.Name(), ".svg")
		for _, dark := range []bool{false, true} {
			for _, size := range []int{24, 48} {
				pixbuf, err := loadToolIcon(name, size, dark)
				if err != nil {
					t.Fatalf("%s dark=%v size=%d: %v", name, dark, size, err)
				}
				if pixbuf.Width() != size || pixbuf.Height() != size || !pixbuf.HasAlpha() {
					t.Fatalf("%s has incorrect raster dimensions or transparency", name)
				}
				purple, neutral := 0, 0
				wantPurple, wantNeutral := [3]byte{0x7c, 0x2a, 0xa8}, [3]byte{0x24, 0x21, 0x2b}
				if dark {
					wantPurple, wantNeutral = [3]byte{0xab, 0x7a, 0xc4}, [3]byte{0xf2, 0xec, 0xf7}
				}
				pixels := pixbuf.Pixels()
				for y := 0; y < size; y++ {
					for x := 0; x < size; x++ {
						i := y*pixbuf.Rowstride() + x*pixbuf.NChannels()
						if pixels[i+3] < 240 {
							continue
						}
						color := [3]byte{pixels[i], pixels[i+1], pixels[i+2]}
						if color == wantPurple {
							purple++
						}
						if color == wantNeutral {
							neutral++
						}
					}
				}
				if purple < 3 || neutral < 3 {
					t.Fatalf("%s dark=%v size=%d is missing a tone (purple=%d neutral=%d)", name, dark, size, purple, neutral)
				}
			}
		}
	}
}
