package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
)

// capture runs fn with stdout replaced by a pipe and returns what was printed.
func capture(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read pipe: %v", err)
	}
	return string(b)
}

// runCmd executes the root command with args and captures stdout. Runtime
// failures call os.Exit via die(), so only success paths are testable here.
func runCmd(t *testing.T, args ...string) string {
	return capture(t, func() {
		rootCmd.SetArgs(args)
		rootCmd.SetOut(os.Stdout)
		if err := rootCmd.Execute(); err != nil {
			t.Fatalf("execute %v: %v", args, err)
		}
	})
}

// newDevToolsServer serves the /json endpoints the tests rely on.
func newDevToolsServer(t *testing.T) *httptest.Server {
	t.Helper()
	var newTabCalls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/json/list":
			_, _ = w.Write([]byte(`[
				{"id":"ABC123","type":"page","title":"Example","url":"https://example.com/","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/page/ABC123"},
				{"id":"DEF456","type":"browser_ui","title":"Tab Search","url":"chrome://tab-search.top-chrome/","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/page/DEF456"}
			]`))
		case r.URL.Path == "/json/new":
			if r.Method == http.MethodPut {
				// Chrome >= 111 accepts PUT; emulate an old build rejecting it.
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			newTabCalls.Add(1)
			_, _ = w.Write([]byte(`{"id":"NEW789","type":"page","title":"New Tab","url":"` + r.URL.Query().Get("url") + `","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/page/NEW789"}`))
		case r.URL.Path == "/json/version":
			_, _ = w.Write([]byte(`{"Browser":"Chrome/151.0.7922.173","Protocol-Version":"1.3","User-Agent":"UA","V8-Version":"15.1","WebKit-Version":"537.36","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/browser/X"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTabsListJSONGolden(t *testing.T) {
	srv := newDevToolsServer(t)
	out := runCmd(t, "tabs", "list", "--api-url", srv.URL, "--json")
	want := `{"items":[{"id":"ABC123","type":"page","title":"Example","url":"https://example.com/"},{"id":"DEF456","type":"browser_ui","title":"Tab Search","url":"chrome://tab-search.top-chrome/"}],"schema_version":1}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestTabsListTypeFilter(t *testing.T) {
	srv := newDevToolsServer(t)
	out := runCmd(t, "tabs", "list", "--type", "page", "--api-url", srv.URL, "--json")
	want := `{"items":[{"id":"ABC123","type":"page","title":"Example","url":"https://example.com/"}],"schema_version":1}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestTabsNewPUTFallback(t *testing.T) {
	srv := newDevToolsServer(t)
	out := runCmd(t, "tabs", "new", "--url", "https://example.org/", "--api-url", srv.URL, "--json")
	want := `{"id":"NEW789","type":"page","title":"New Tab","url":"https://example.org/"}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestBrowserJSONGolden(t *testing.T) {
	srv := newDevToolsServer(t)
	out := runCmd(t, "browser", "--api-url", srv.URL, "--json")
	want := `{"Browser":"Chrome/151.0.7922.173","Protocol-Version":"1.3","User-Agent":"UA","V8-Version":"15.1","WebKit-Version":"537.36","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/browser/X"}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestResolveTarget(t *testing.T) {
	srv := newDevToolsServer(t)
	cl := newClientFor(srv.URL)

	got, err := resolveTarget(cl, "")
	if err != nil || got.ID != "ABC123" {
		t.Fatalf("default resolution: %v %+v", err, got)
	}
	got, err = resolveTarget(cl, "abc123")
	if err != nil || got.ID != "ABC123" {
		t.Fatalf("id resolution: %v %+v", err, got)
	}
	got, err = resolveTarget(cl, "example.com")
	if err != nil || got.ID != "ABC123" {
		t.Fatalf("substring resolution: %v %+v", err, got)
	}
	got, err = resolveTarget(cl, "Tab Search")
	if err != nil || got.ID != "DEF456" {
		t.Fatalf("title resolution: %v %+v", err, got)
	}
	if _, err := resolveTarget(cl, "nothing-matches"); err == nil {
		t.Fatal("expected error for unmatched spec")
	}
}
