package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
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

// newDevToolsServer serves the /json endpoints the tests rely on, plus a
// fake CDP WebSocket for Page.navigate.
func newDevToolsServer(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/devtools/") {
			up := websocket.Upgrader{}
			ws, err := up.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			var msg struct {
				ID     int    `json:"id"`
				Method string `json:"method"`
				Params struct {
					URL string `json:"url"`
				} `json:"params"`
			}
			for {
				if err := ws.ReadJSON(&msg); err != nil {
					return
				}
				switch msg.Method {
				case "Page.navigate":
					_ = ws.WriteJSON(map[string]any{"id": msg.ID, "result": map[string]any{}})
					_ = ws.WriteJSON(map[string]any{"method": "Page.loadEventFired", "params": map[string]any{}})
				case "Runtime.evaluate":
					_ = ws.WriteJSON(map[string]any{"id": msg.ID, "result": map[string]any{
						"result": map[string]any{"type": "string", "value": "https://example.org/final"},
					}})
				default:
					_ = ws.WriteJSON(map[string]any{"id": msg.ID, "result": map[string]any{}})
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/json/list":
			wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")
			_, _ = w.Write([]byte(`[
				{"id":"ABC123","type":"page","title":"Example","url":"https://example.com/","webSocketDebuggerUrl":"` + wsBase + `/devtools/page/ABC123"},
				{"id":"DEF456","type":"browser_ui","title":"Tab Search","url":"chrome://tab-search.top-chrome/","webSocketDebuggerUrl":"` + wsBase + `/devtools/page/DEF456"}
			]`))
		case r.URL.Path == "/json/new":
			if r.Method == http.MethodPut {
				// Chrome >= 111 accepts PUT; emulate an old build rejecting it.
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/devtools/page/NEW789"
			_, _ = w.Write([]byte(`{"id":"NEW789","type":"page","title":"New Tab","url":"` + r.URL.Query().Get("url") + `","webSocketDebuggerUrl":"` + wsURL + `"}`))
		case r.URL.Path == "/json/version":
			_, _ = w.Write([]byte(`{"Browser":"Chrome/151.0.7922.173","Protocol-Version":"1.3","User-Agent":"UA","V8-Version":"15.1","WebKit-Version":"537.36","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/browser/X"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTabsGolden(t *testing.T) {
	srv := newDevToolsServer(t)
	out := runCmd(t, "tabs", "--api-url", srv.URL)
	want := `{"tabs":[{"id":"ABC123","title":"Example","url":"https://example.com/"}]}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestOpenPUTFallback(t *testing.T) {
	srv := newDevToolsServer(t)
	out := runCmd(t, "open", "https://example.org/", "--api-url", srv.URL)
	want := `{"id":"NEW789","url":"https://example.org/final"}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestStatusGolden(t *testing.T) {
	srv := newDevToolsServer(t)
	out := runCmd(t, "status", "--api-url", srv.URL)
	want := `{"ok":true,"browser":"Chrome/151.0.7922.173"}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestTwoArgs(t *testing.T) {
	if spec, arg := twoArgs([]string{"https://a/"}); spec != "" || arg != "https://a/" {
		t.Fatalf("one arg: %q %q", spec, arg)
	}
	if spec, arg := twoArgs([]string{"example.com", "1+1"}); spec != "example.com" || arg != "1+1" {
		t.Fatalf("two args: %q %q", spec, arg)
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
