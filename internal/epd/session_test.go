package epd

import (
	"strings"
	"testing"

	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

// Every model's whole session, for Show and for one calibration cycle, with the pauses
// between commands. The upstream traces (trace_test.go) prove the bytes of Show; they
// hold neither pauses nor Clear. The files under testdata/session were written by the
// drivers as they ran before being merged, so a refactoring that changes a delay or the
// calibration shows up here.
func TestDriverSessions(t *testing.T) {
	eachPanel(t, func(t *testing.T, m model) {
		d := newRig(m, &pauses{}, fault{})
		f := patternFrame(m.w, m.h)
		if _, ok := m.driver.(onHAT); ok && blackOnly(m) {
			clear(f.Red) // as it was recorded
		}
		var out strings.Builder
		for _, step := range []struct {
			name string
			run  func() error
		}{
			{"show", func() error { return d.Show(f) }},
			{"clear", func() error { return d.Clear(1) }},
			{"wrong frame", func() error {
				if err := d.Show(render.Frame{W: 10, H: 10}); err == nil {
					t.Error("accepted a frame of the wrong size")
				}
				return nil
			}},
		} {
			if err := step.run(); err != nil {
				t.Fatalf("%s: %v", step.name, err)
			}
			out.WriteString("# " + step.name + "\n")
			for _, op := range d.log() {
				out.WriteString(op + "\n")
			}
		}
		testkit.Golden(t, "session/"+m.code+".txt", out.String())
	})
}
