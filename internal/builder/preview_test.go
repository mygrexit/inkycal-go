package builder

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPreviewRendersPageAndReportsErrors(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	rec := do(t, s, "POST", "/api/preview", gridSettings, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got struct {
		Image         string `json:"image"`
		Width, Height int
		Errors        []struct {
			Position int    `json:"position"`
			Error    string `json:"error"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	b64, ok := strings.CutPrefix(got.Image, "data:image/png;base64,")
	if !ok {
		t.Fatalf("image %.40q", got.Image)
	}
	raw, _ := base64.StdEncoding.DecodeString(b64)
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	// 7.5" panel is 800×480: the page is portrait, 480 wide.
	if b := img.Bounds(); b.Dx() != 480 || b.Dy() != 800 || got.Width != 480 || got.Height != 800 {
		t.Errorf("image %v, reported %dx%d", b, got.Width, got.Height)
	}
	if r, g, _, _ := img.At(120, 400).RGBA(); r>>8 < 150 || g>>8 > 60 {
		t.Error("no red dot in the left module")
	}
	if len(got.Errors) != 1 || got.Errors[0].Position != 2 {
		t.Fatalf("errors %+v", got.Errors)
	}
	if strings.Contains(got.Errors[0].Error, "SECRET") {
		t.Errorf("secret leaked: %s", got.Errors[0].Error)
	}
	if rec := do(t, s, "POST", "/api/preview", `{"model": "nope", "modules": []}`, true); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown model: %d", rec.Code)
	}
	if _, err := io.ReadAll(rec.Body); err != nil {
		t.Fatal(err)
	}
}

// A b/w panel prints the colour layer black: the preview must not show red there,
// and a yellow colour ink shows yellow.
func TestPreviewUsesThePanelsInks(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	pixel := func(settings string) (r, g, b uint32) {
		rec := do(t, s, "POST", "/api/preview", settings, true)
		var got struct{ Image string }
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(got.Image, "data:image/png;base64,"))
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		r, g, b, _ = img.At(120, 400).RGBA()
		return r >> 8, g >> 8, b >> 8
	}
	if r, g, b := pixel(strings.Replace(gridSettings, "epd_7_in_5_v2_colour", "epd_7_in_5_v2", 1)); r != 0 || g != 0 || b != 0 {
		t.Errorf("b/w panel dot = %d,%d,%d, want black", r, g, b)
	}
	if r, g, _ := pixel(strings.Replace(gridSettings, `"keep": "me"`, `"colour_ink": "yellow"`, 1)); r < 200 || g < 150 {
		t.Errorf("yellow colour ink dot = %d,%d", r, g)
	}
	rec := do(t, s, "GET", "/api/catalog", "", true)
	if !strings.Contains(rec.Body.String(), `"epd_7_in_5_v2":{"model":"epd_7_in_5_v2","name":"Waveshare 7.5″ V2 · black, white","inches":7.5,"inks":"bw"`) {
		t.Errorf("catalog panels missing: %.300s", rec.Body.String())
	}
}
