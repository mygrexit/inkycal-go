package builder

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// handler answers an API request with the JSON it returns. An error is answered as plain
// text, which the page shows as it is.
type handler func(w http.ResponseWriter, r *http.Request) ([]byte, error)

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := h(w, r)
	if err != nil {
		status := http.StatusInternalServerError
		if ref, ok := errors.AsType[*refusal](err); ok {
			status = ref.status
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body) // it fails when the browser is gone: nobody left to tell
}

// refusal is an error answered with its own HTTP status; every other error is a 500.
type refusal struct {
	status int
	text   string
}

func (r *refusal) Error() string { return r.text }

func refuse(status int, text string) error { return &refusal{status, text} }

func toJSON(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	return append(data, '\n'), err
}

// readBody reads a request body of at most limit bytes; tooBig is the error beyond that.
func readBody(w http.ResponseWriter, r *http.Request, limit int64, tooBig string) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return nil, refuse(http.StatusRequestEntityTooLarge, tooBig)
	}
	if err != nil {
		return nil, refuse(http.StatusBadRequest, err.Error())
	}
	return body, nil
}
