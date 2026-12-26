package builder

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"inkycal/internal/fetch"
	"inkycal/internal/problem"
)

func TestExplainErrors(t *testing.T) {
	for kind := problem.UnknownModule; kind.String() != "unknown"; kind++ {
		if explain(problem.Mark(kind, errors.New("x"))) == "" {
			t.Errorf("%v: no advice", kind)
		}
	}
	if got := explain(errors.New("weird")); got != "" {
		t.Errorf("unknown error got advice %q", got)
	}
	msg, hint := userError(fmt.Errorf("weather: %w", &fetch.StatusError{URL: "https://x/w?appid=SECRET", Code: 401}))
	if strings.Contains(msg, "SECRET") || !strings.Contains(hint, "key") {
		t.Errorf("userError: %q / %q", msg, hint)
	}
}
