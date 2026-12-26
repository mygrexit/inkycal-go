package builder

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"inkycal/internal/atomicfile"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

const maxFont = 5 << 20

// fontName keeps uploads to plain file names inside fonts/.
var fontName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,59}\.(?i:ttf|otf)$`)

func (s *Server) fontDir() string { return filepath.Join(filepath.Dir(s.cfg.SettingsPath), "fonts") }

// coverage samples tell which scripts a font can write.
var coverage = map[string]string{"latin": "AZaz09", "german": "äöüßÄÖÜ", "greek": "αβγΩώ", "cyrillic": "абвЖЯ"}

type fontInfo struct {
	Name     string          `json:"name"`
	Path     string          `json:"path"` // as written into settings.json
	Coverage map[string]bool `json:"coverage"`
}

func (s *Server) listFonts(http.ResponseWriter, *http.Request) ([]byte, error) {
	out := []fontInfo{}
	entries, _ := os.ReadDir(s.fontDir()) // sorted by name; no folder, no fonts
	for _, e := range entries {
		if e.IsDir() || !fontName.MatchString(e.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.fontDir(), e.Name()))
		if err != nil {
			continue
		}
		f, err := opentype.Parse(data)
		if err != nil {
			continue
		}
		info := fontInfo{Name: e.Name(), Path: "fonts/" + e.Name(), Coverage: map[string]bool{}}
		var buf sfnt.Buffer
		for script, sample := range coverage {
			info.Coverage[script] = !strings.ContainsFunc(sample, func(r rune) bool {
				i, err := f.GlyphIndex(&buf, r)
				return err != nil || i == 0 // not in the font
			})
		}
		out = append(out, info)
	}
	return toJSON(out)
}

func (s *Server) putFont(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	name := r.PathValue("name")
	if !fontName.MatchString(name) {
		return nil, refuse(http.StatusBadRequest, "font name: letters, digits, . _ - and .ttf or .otf")
	}
	data, err := readBody(w, r, maxFont, "font larger than 5 MiB")
	if err != nil {
		return nil, err
	}
	if _, err := opentype.Parse(data); err != nil {
		return nil, refuse(http.StatusBadRequest, "not a TrueType or OpenType font: "+err.Error())
	}
	if err := os.MkdirAll(s.fontDir(), 0o755); err != nil {
		return nil, err
	}
	// fonts are not secret
	if err := atomicfile.Write(filepath.Join(s.fontDir(), name), data, 0o644, true); err != nil {
		return nil, err
	}
	return toJSON(fontInfo{Name: name, Path: "fonts/" + name})
}
