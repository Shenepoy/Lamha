package ui

import (
	"fmt"
	"sync"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/lamha-app/lamha/internal/typography"
)

var typographyCSSOnce sync.Once

func ensureTypography() {
	typography.Ensure()
	// Do not consume Once before a display exists (for example, headless tests).
	display := gdk.DisplayGetDefault()
	if display == nil {
		return
	}
	typographyCSSOnce.Do(func() {
		provider := gtk.NewCSSProvider()
		// Set families only: retain desktop font size, DPI and accessibility
		// scaling. Private names select our bundled faces instead of host copies.
		provider.LoadFromData(fmt.Sprintf(`
* { font-family: "%s", "%s", sans-serif; }
.monospace { font-family: "%s", "%s", monospace; }
`, typography.LatinFamily, typography.ArabicFamily, typography.MonoFamily, typography.ArabicFamily))
		gtk.StyleContextAddProviderForDisplay(display, provider, gtk.STYLE_PROVIDER_PRIORITY_APPLICATION+1)
	})
}
