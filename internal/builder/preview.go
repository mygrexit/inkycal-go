package builder

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/color"
	"image/png"
	"net/http"
	"time"

	"inkycal/internal/app"
	"inkycal/internal/epd"
)

const previewTimeout = 20 * time.Second

// The colour layer as the panels show it (sampled from photos, not screen red).
var (
	colourRed    = color.RGBA{196, 22, 28, 255}
	colourYellow = color.RGBA{230, 190, 0, 255}
)

type moduleError struct {
	Position int    `json:"position"` // 1-based index in settings order
	Name     string `json:"name"`
	Error    string `json:"error"`
	Hint     string `json:"hint,omitempty"` // what to do, in plain words
}

// preview draws the settings it is sent, without saving them.
func (s *Server) preview(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	_, st, err := s.readSettings(w, r)
	if err != nil {
		return nil, err
	}
	panel, _ := epd.Find(st.Model) // readSettings checked it
	client := s.cached
	if r.URL.Query().Get("refresh") == "1" {
		client = s.live
	}
	s.renderMu.Lock()
	defer s.renderMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), previewTimeout)
	defer cancel()
	start := time.Now()
	composed, err := app.Compose(ctx, app.ComposeOptions{
		Settings: st, PanelW: panel.W, PanelH: panel.H, Fetch: client, Loc: time.Local, Registry: s.cfg.Registry,
	}, s.now())
	if err != nil {
		return nil, refuse(http.StatusBadRequest, userMessage(err))
	}
	colour := colourRed
	if st.ColourInk == "yellow" {
		colour = colourYellow
	}
	var img bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&img, composed.Canvas.PreviewInks(panel.Inks, colour)); err != nil {
		return nil, err
	}
	errs := []moduleError{}
	for i, m := range composed.Modules {
		if m.Err != nil {
			msg, hint := userError(m.Err)
			errs = append(errs, moduleError{i + 1, st.Modules[i].Name, msg, hint})
		}
	}
	return toJSON(map[string]any{
		"image":   "data:image/png;base64," + base64.StdEncoding.EncodeToString(img.Bytes()),
		"width":   composed.Canvas.W,
		"height":  composed.Canvas.H,
		"errors":  errs,
		"took_ms": time.Since(start).Milliseconds(),
	})
}
