package i18n

import "testing"

func TestLanguageIsArabic(t *testing.T) {
	cases := map[string]bool{
		"ar":          true,
		"ar_SA.UTF-8": true,
		"ar_EG":       true,
		"ar-SA":       true,
		"ar-EG.UTF-8": true,
		"en_US.UTF-8": false,
		"C":           false,
		"C.UTF-8":     false,
		"fr_FR.UTF-8": false,
	}
	for tag, want := range cases {
		if got := languageIsArabic(tag); got != want {
			t.Fatalf("languageIsArabic(%q) = %v, want %v", tag, got, want)
		}
	}
}

func TestArabicLanguageTagOverride(t *testing.T) {
	SetLanguage("ar-SA")
	t.Cleanup(func() { SetLanguage("system") })
	if !Arabic() {
		t.Fatal("Arabic BCP-47 language override was ignored")
	}
}

func TestSetLanguageArabic(t *testing.T) {
	SetLanguage("ar")
	t.Cleanup(func() { SetLanguage("system") })
	if !Arabic() || T("Settings") == "Settings" {
		t.Fatalf("SetLanguage(ar) Arabic=%v Settings=%q", Arabic(), T("Settings"))
	}
}

func TestArabicMessagesCoverCommonUI(t *testing.T) {
	for _, key := range []string{"Move marks", "Pen", "Arrow", "Ellipse", "Text", "Capture area", "Area", "Recent", "Main menu", "Copy path", "Delete", "Appearance", "Dark", "Language", "About Me", "Source Code", "Updates", "Toolbar", "Screen edge", "Lock toolbar in place", "Free", "Magnifier zoom", "Snap when dropped", "Start on login", "Renumber later steps", "Delete steps at 0", "Decrease step number", "Increase step number", "Save location", "Choose", "File format", "PNG (lossless)", "JPEG (smaller files)", "JPEG XL (lossless)", "AVIF (smaller files)", "Could not load image: %v", "Format for new captures. PNG and JPEG XL are lossless; JPEG and AVIF use lossy compression."} {
		if arabicMessages[key] == "" {
			t.Fatalf("missing Arabic for %q", key)
		}
	}
}
