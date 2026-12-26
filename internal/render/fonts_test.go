package render

import (
	"testing"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// covers reports whether the font has a glyph for every character of text but spaces.
func covers(f *opentype.Font, text string) bool {
	var buf sfnt.Buffer
	for _, r := range text {
		if i, err := f.GlyphIndex(&buf, r); r != ' ' && (err != nil || i == 0) {
			return false
		}
	}
	return true
}

// Every embedded font must parse and cover the characters the modules write with it.
func TestFontsCoverTheirScripts(t *testing.T) {
	for id, text := range map[FontID]string{
		FontDefault: "Dienstag 13. Oktober 10:00–11:00 °äöüß",
		FontBold:    "14° 8° Mi, 15. Okt",
		FontDisplay: "Oktober Dienstag η χελώνα το σπίτι ο σκύλος άέήίόύώϊΐ",
		FontEmoji:   "🐢🐶🐱🦁🐘🍎🚗🌞⭐🏠⚽",
	} {
		if !covers(embeddedFont(fontFiles[id]), text) {
			t.Errorf("font %d lacks a character of %q", id, text)
		}
	}
	for id := range fontFiles {
		embeddedFont(fontFiles[id]) // panics if it does not parse
	}
}
