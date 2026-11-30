package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// failingWriter is a ResponseWriter whose Write always fails, so the
// write-error branches can be exercised. Header and WriteHeader still behave.
type failingWriter struct {
	header http.Header
	status int
}

func (f *failingWriter) Header() http.Header {
	if f.header == nil {
		f.header = http.Header{}
	}
	return f.header
}

func (f *failingWriter) WriteHeader(status int) { f.status = status }

func (f *failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusCreated, map[string]string{"hello": "world"})

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if got, want := rec.Body.String(), `{"hello":"world"}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestWriteJSONFailsClosedOnEncodeError(t *testing.T) {
	rec := httptest.NewRecorder()
	// A channel cannot be marshaled, forcing the error branch.
	writeJSON(rec, http.StatusOK, make(chan int))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	want := `{"error":{"code":"internal","message":"something went wrong"}}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestWriteJSONWriteFailureDoesNotPanic(t *testing.T) {
	w := &failingWriter{}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})

	if w.status != http.StatusOK {
		t.Errorf("status = %d, want %d", w.status, http.StatusOK)
	}
}

func TestWriteNoContent(t *testing.T) {
	rec := httptest.NewRecorder()
	writeNoContent(rec)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
}
