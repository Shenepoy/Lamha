package ui

import (
	"mime"
	"net/http"
	"path/filepath"
	"strings"
)

func imageClipboardMIME(path string, data []byte) string {
	// Imported images or older annotation saves may have misleading extensions.
	if mimeType := http.DetectContentType(data); strings.HasPrefix(mimeType, "image/") {
		return mimeType
	}
	if mimeType := mime.TypeByExtension(filepath.Ext(path)); strings.HasPrefix(mimeType, "image/") {
		return mimeType
	}
	return "image/png"
}
