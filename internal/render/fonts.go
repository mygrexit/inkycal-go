package render

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// FontID selects one of the embedded fonts.
type FontID int

const (
	FontDefault  FontID = iota // NotoSans SemiCondensed Medium (Inkycal's default)
	FontRegular                // NotoSans SemiCondensed
	FontWeather                // Weather Icons
	FontMaterial               // Material Icons
	FontBold                   // NotoSans SemiCondensed Bold
	FontDisplay                // Noto Serif Display SemiBold (Latin + Greek)
	FontEmoji                  // Noto Emoji, monochrome outlines
)

//go:embed fonts/*.ttf
var fontFS embed.FS

// Fonts returns the embedded fonts as fonts/<file>.ttf.
func Fonts() fs.FS { return fontFS }

// fontFiles are the files in fonts/ behind the roles, without a theme.
var fontFiles = map[FontID]string{
	FontDefault:  "NotoSans-SemiCondensedMedium.ttf",
	FontRegular:  "NotoSans-SemiCondensed.ttf",
	FontWeather:  "weathericons-regular-webfont.ttf",
	FontMaterial: "MaterialIcons.ttf",
	FontBold:     "NotoSans-SemiCondensedBold.ttf",
	FontDisplay:  "NotoSerifDisplay-SemiBold.ttf",
	FontEmoji:    "NotoEmoji.ttf",
}

var (
	fontMu    sync.Mutex
	fontCache = map[string]*opentype.Font{}
	warned    = map[string]bool{} // font problems already logged
)

// parsedFont reads and parses a font once per key. Parsed fonts are safe for concurrent
// use; faces are not.
func parsedFont(key string, read func() ([]byte, error)) (*opentype.Font, error) {
	fontMu.Lock()
	defer fontMu.Unlock()
	if f, ok := fontCache[key]; ok {
		return f, nil
	}
	data, err := read()
	if err != nil {
		return nil, err
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	fontCache[key] = f
	return f, nil
}

// embeddedFont returns a font from fonts/. The names are ours, so an error is a bug.
func embeddedFont(name string) *opentype.Font {
	f, err := parsedFont("embedded "+name, func() ([]byte, error) { return fontFS.ReadFile("fonts/" + name) })
	if err != nil {
		panic(fmt.Sprintf("embedded font %s: %v", name, err))
	}
	return f
}

const maxFontFile = 20 << 20

// customFont returns the user's font at path. It is known by path, size and modification
// time and failures are not kept, so a running builder picks up a font that is uploaded or
// replaced later.
func customFont(path string) (*opentype.Font, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, errors.New("not a regular file")
	case info.Size() > maxFontFile:
		return nil, errors.New("larger than 20 MiB")
	}
	key := fmt.Sprintf("file %s:%d:%d", path, info.Size(), info.ModTime().UnixNano())
	return parsedFont(key, func() ([]byte, error) { return os.ReadFile(path) })
}

// warnFont logs a font problem once, not for every canvas that uses the font.
func warnFont(path string, err error) {
	fontMu.Lock()
	defer fontMu.Unlock()
	if msg := path + err.Error(); !warned[msg] {
		warned[msg] = true
		slog.Warn("font unusable, drawing with the default font", "font", path, "err", err)
	}
}

// HasGlyphs reports whether the font can draw every rune of s.
func HasGlyphs(id FontID, s string) bool {
	var buf sfnt.Buffer
	f := embeddedFont(fontFiles[id])
	for _, r := range s {
		if i, err := f.GlyphIndex(&buf, r); err != nil || i == 0 {
			return false
		}
	}
	return true
}
