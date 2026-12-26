package epd

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Every driver sends what upstream's Python driver sent for the same picture. The golden
// files come from tools/epdtrace (regen.sh, regen12.sh, trace_5in83b_v2.py), never from
// this program. The IT8951 has no trace: upstream drives it with a C program, see
// it8951_test.go.
func TestDriversMatchUpstreamTraces(t *testing.T) {
	eachPanel(t, func(t *testing.T, m model) {
		if _, ok := m.driver.(onIT8951); ok {
			t.Skip("no upstream trace")
		}
		golden, err := os.ReadFile(filepath.Join("testdata", "trace", m.code+".txt"))
		if err != nil {
			t.Fatalf("golden trace missing (see tools/epdtrace): %v", err)
		}
		want := string(golden)
		f := patternFrame(m.w, m.h)
		if blackOnly(m) {
			clear(f.Red) // the tracers give upstream's b/w drivers only the black band
		}
		if m.code == "epd_12_in_48_colour_V2" {
			// Upstream's M2_ReadBusy sends one extra 0x71 (get status) before its loop,
			// which this hardware-tested driver leaves out (harmless: a status read).
			const m2 = "cmd M2 71\n"
			adjusted := strings.Replace(want, m2+m2+m2, m2+m2, 1)
			if adjusted == want {
				t.Fatal("upstream trace no longer has the extra M2 status command; update this test")
			}
			want = adjusted
		}
		d := newRig(m, nil, fault{})
		if err := d.Show(f); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(d.log(), "\n") + "\n"; got != want {
			t.Errorf("differs from upstream: %s", firstDiff(want, got))
		}
	})
}

// firstDiff shows the first differing line.
func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range min(len(w), len(g)) {
		if w[i] != g[i] {
			return "line " + strconv.Itoa(i+1) + ": want " + strconv.Quote(w[i]) + ", got " + strconv.Quote(g[i])
		}
	}
	return "lengths differ"
}
