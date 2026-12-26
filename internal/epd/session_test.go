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
	type session struct {
		d   Display
		log func() []string // what d sent since the last call
	}
	drivers := map[string]func(*pauses) session{}
	for model, newDriver := range traced {
		drivers[model] = func(p *pauses) session {
			bus := &traceBus{pauses: p}
			return session{newDriver(bus, p.sleep), func() []string {
				bus.flush()
				ops := p.appendTo(bus.ops)
				bus.ops, bus.busy = nil, 0
				return ops
			}}
		}
	}
	for model, newDriver := range map[string]func(Bus12, *pauses) Display{
		"epd_12_in_48":           func(b Bus12, p *pauses) Display { return NewEPD12in48(b, p.sleep) },
		"epd_12_in_48_colour":    func(b Bus12, p *pauses) Display { return NewEPD12in48Colour(b, p.sleep) },
		"epd_12_in_48_colour_V2": func(b Bus12, p *pauses) Display { return NewEPD12in48V2(b, p.sleep) },
	} {
		drivers[model] = func(p *pauses) session {
			bus := &traceBus12{pauses: p}
			return session{newDriver(bus, p), func() []string {
				bus.flush()
				ops := p.appendTo(bus.ops)
				bus.ops, bus.busy = nil, 0
				return ops
			}}
		}
	}
	for _, model := range []string{"7_in_8", "9_in_7", "10_in_3"} {
		drivers[model] = func(p *pauses) session {
			bus := &fakeIT8951{panelW: Models[model][0], panelH: Models[model][1], lut: "M841", pauses: p}
			d, err := NewIT8951(bus, p.sleep, model, "1.48")
			if err != nil {
				t.Fatal(err)
			}
			return session{d, func() []string {
				ops := p.appendTo(bus.ops)
				bus.ops = nil
				return ops
			}}
		}
	}
	for model := range Models {
		newDriver, ok := drivers[model]
		if !ok {
			if !strings.HasPrefix(model, "image_file") { // writes PNGs: imagefile_test.go
				t.Errorf("%s: no session test", model)
			}
			continue
		}
		t.Run(model, func(t *testing.T) {
			t.Parallel()
			s := newDriver(&pauses{})
			w, h := s.d.Size()
			var out strings.Builder
			for _, step := range []struct {
				name string
				run  func() error
			}{
				{"show", func() error { return s.d.Show(patternFrame(w, h)) }},
				{"clear", func() error { return s.d.Clear(1) }},
				{"wrong frame", func() error {
					if err := s.d.Show(render.Frame{W: 10, H: 10}); err == nil {
						t.Error("accepted a frame of the wrong size")
					}
					return nil
				}},
			} {
				if err := step.run(); err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}
				out.WriteString("# " + step.name + "\n")
				for _, op := range s.log() {
					out.WriteString(op + "\n")
				}
			}
			testkit.Golden(t, "session/"+model+".txt", out.String())
		})
	}
}
