package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoDecodesJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/list" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"ABC","type":"page","title":"T","url":"https://x/","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/page/ABC"}]`))
	}))
	defer srv.Close()

	c := New(Config{APIURL: srv.URL})
	var out []map[string]any
	status, err := c.Do("GET", "/json/list", nil, nil, &out)
	if err != nil || status != 200 {
		t.Fatalf("status=%d err=%v", status, err)
	}
	if len(out) != 1 || out[0]["id"] != "ABC" {
		t.Fatalf("unexpected payload: %+v", out)
	}
}

func TestDoSurfacesNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Target not found", http.StatusNotFound)
	}))
	defer srv.Close()

	c := New(Config{APIURL: srv.URL})
	status, err := c.Do("GET", "/json/close/NOPE", nil, nil, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if status != 404 {
		t.Fatalf("expected 404, got %d", status)
	}
}

func TestDoNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.Close() // immediately closed

	c := New(Config{APIURL: srv.URL, MaxRetries: 1})
	status, err := c.Do("GET", "/json/version", nil, nil, nil)
	if err == nil || status != 0 {
		t.Fatalf("expected network error with status 0, got status=%d err=%v", status, err)
	}
}
