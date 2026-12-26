package builder

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"inkycal/internal/fetch"
	"inkycal/internal/problem"
)

// problemOf is the error of loading address.
func problemOf(t *testing.T, address string) error {
	t.Helper()
	_, err := (&fetch.Client{HTTP: http.DefaultClient}).Get(t.Context(), address, nil)
	if err == nil {
		t.Fatalf("%q loads", address)
	}
	return err
}

func TestExplainErrors(t *testing.T) {
	for kind := problem.UnknownModule; kind.String() != "unknown"; kind++ {
		if explain(problem.Mark(kind, errors.New("x"))) == "" {
			t.Errorf("%v: no advice", kind)
		}
	}
	if got := explain(errors.New("weird")); got != "" {
		t.Errorf("unknown error got advice %q", got)
	}
	if got := explain(problemOf(t, "just nonsense")); !strings.Contains(got, "not a web address") {
		t.Errorf("an address that is none: %q", got)
	}
	msg, hint := userError(fmt.Errorf("weather: %w", &fetch.StatusError{URL: "https://x/w?appid=SECRET", Code: 401}))
	if strings.Contains(msg, "SECRET") || !strings.Contains(hint, "key") {
		t.Errorf("userError: %q / %q", msg, hint)
	}
}
