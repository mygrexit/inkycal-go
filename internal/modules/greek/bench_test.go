package greek

import (
	"encoding/json"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/modules"
)

// BenchmarkGenerateTall lays out the word on a tall tile, where the fitting loops run longest.
func BenchmarkGenerateTall(b *testing.B) {
	common := config.Common{Size: [2]int{480, 480}, PaddingX: 10, PaddingY: 10, FontSize: 14, Language: "de"}
	m, err := Def.New(common, json.RawMessage(`{}`))
	if err != nil {
		b.Fatal(err)
	}
	env := &modules.Env{Now: time.Date(2026, 10, 30, 7, 0, 0, 0, time.UTC), Loc: time.UTC}
	for b.Loop() {
		if _, err := m.Generate(b.Context(), env); err != nil {
			b.Fatal(err)
		}
	}
}
