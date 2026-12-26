package builder

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"inkycal/internal/atomicfile"
	"inkycal/internal/config"
	"inkycal/internal/epd"
)

const maxSettings = 1 << 20

// newSettings is what an empty builder starts from.
const newSettings = `{
    "model": "epd_7_in_5_v2_colour",
    "update_interval": 60,
    "orientation": 0,
    "info_section": false,
    "image_hash": true,
    "grid": {"columns": 12, "rows": 16},
    "modules": []
}
`

func (s *Server) getSettings(w http.ResponseWriter, _ *http.Request) ([]byte, error) {
	data, err := os.ReadFile(s.cfg.SettingsPath)
	if errors.Is(err, os.ErrNotExist) {
		w.Header().Set("X-Inkycal-New", "1")
		return []byte(newSettings), nil
	}
	if err != nil {
		return nil, err
	}
	return data, checkJSON(s.cfg.SettingsPath, data)
}

// checkJSON says where a file that was edited by hand is broken.
func checkJSON(path string, data []byte) error {
	data = bytes.TrimPrefix(data, []byte("\ufeff")) // Windows editors put a byte order mark first
	wrong, ok := errors.AsType[*json.SyntaxError](json.Unmarshal(data, new(json.RawMessage)))
	if !ok {
		return nil
	}
	before := data[:max(0, wrong.Offset-1)]
	line := 1 + bytes.Count(before, []byte("\n"))
	column := len(before) - bytes.LastIndexByte(before, '\n')
	return refuse(http.StatusUnprocessableEntity, fmt.Sprintf("%s has a mistake in line %d, column %d: %v", path, line, column, wrong))
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	body, _, err := s.readSettings(w, r)
	if err != nil {
		return nil, err
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, body, "", "    "); err != nil {
		return nil, refuse(http.StatusBadRequest, err.Error())
	}
	pretty.WriteByte('\n')
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := saveFile(s.cfg.SettingsPath, pretty.Bytes()); err != nil {
		return nil, err
	}
	return toJSON(map[string]string{"saved": s.cfg.SettingsPath})
}

// readSettings reads and validates a request body; the JSON is kept verbatim so keys
// this program does not know survive a save.
func (s *Server) readSettings(w http.ResponseWriter, r *http.Request) ([]byte, *config.Settings, error) {
	body, err := readBody(w, r, maxSettings, "settings larger than 1 MiB")
	if err != nil {
		return nil, nil, err
	}
	st, err := config.Parse(body, "settings")
	if err != nil {
		return nil, nil, refuse(http.StatusBadRequest, userMessage(err))
	}
	st.SetDir(filepath.Dir(s.cfg.SettingsPath)) // custom fonts are relative to settings.json
	if _, ok := epd.Find(st.Model); !ok {
		return nil, nil, refuse(http.StatusBadRequest, fmt.Sprintf("display model %q not supported", st.Model))
	}
	return body, st, nil
}

// saveFile replaces settings.json and keeps the previous one as .bak. It holds API keys:
// the file keeps its mode, a new one (and every backup) is owner-only. A link stays one:
// the file it points to is replaced, as that is what the panel reads.
func saveFile(path string, data []byte) error {
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if old, err := os.ReadFile(path); err == nil {
		if err := atomicfile.Write(path+".bak", old, 0o600, false); err != nil {
			return err
		}
	}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	return atomicfile.Write(path, data, mode, true)
}
