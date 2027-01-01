package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func resetMaxCharsFlag(t *testing.T) {
	t.Helper()
	f := rootCmd.PersistentFlags().Lookup("max-chars")
	_ = f.Value.Set("0")
	f.Changed = false
	t.Cleanup(func() {
		_ = f.Value.Set("0")
		f.Changed = false
	})
}

func TestMaxCharsFromEnv(t *testing.T) {
	srv := newDevToolsServer(t)
	resetMaxCharsFlag(t)
	t.Setenv("BRAVECTL_MAX_CHARS", "5")
	out := runCmd(t, "eval", "ABC123", "1", "--api-url", srv.URL)
	want := `{"type":"string","value":"https","truncated":true,"total_chars":25}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestMaxCharsFlagOverridesEnv(t *testing.T) {
	srv := newDevToolsServer(t)
	resetMaxCharsFlag(t)
	t.Setenv("BRAVECTL_MAX_CHARS", "5")
	out := runCmd(t, "eval", "ABC123", "1", "--max-chars", "10", "--api-url", srv.URL)
	want := `{"type":"string","value":"https://ex","truncated":true,"total_chars":25}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestEvalTruncatesStringValue(t *testing.T) {
	srv := newDevToolsServer(t)
	resetMaxCharsFlag(t)
	out := runCmd(t, "eval", "ABC123", "1", "--max-chars", "10", "--api-url", srv.URL)
	want := `{"type":"string","value":"https://ex","truncated":true,"total_chars":25}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestTextTruncatesStringValue(t *testing.T) {
	srv := newDevToolsServer(t)
	resetMaxCharsFlag(t)
	out := runCmd(t, "text", "ABC123", "--max-chars", "5", "--api-url", srv.URL)
	want := `{"text":"https","truncated":true,"total_chars":25}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestTabsMaxItems(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/list" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`[
			{"id":"A","type":"page","title":"One","url":"https://one/"},
			{"id":"B","type":"page","title":"Two","url":"https://two/"}
		]`))
	}))
	t.Cleanup(srv.Close)
	out := runCmd(t, "tabs", "--max-items", "1", "--api-url", srv.URL)
	want := `{"tabs":[{"id":"A","title":"One","url":"https://one/"}],"truncated":true,"total_items":2}` + "\n"
	if out != want {
		t.Fatalf("golden mismatch:\n got: %s\nwant: %s", out, want)
	}
}

func TestConsoleTruncatesTextAndItems(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/devtools/") {
			up := websocket.Upgrader{}
			ws, err := up.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			for {
				var msg struct {
					ID     int    `json:"id"`
					Method string `json:"method"`
				}
				if err := ws.ReadJSON(&msg); err != nil {
					return
				}
				_ = ws.WriteJSON(map[string]any{"id": msg.ID, "result": map[string]any{}})
				if msg.Method == "Runtime.enable" {
					for _, text := range []string{"abcdef", "ghijkl"} {
						_ = ws.WriteJSON(map[string]any{
							"method": "Runtime.consoleAPICalled",
							"params": map[string]any{
								"type": "log",
								"args": []map[string]any{{"type": "string", "value": text}},
							},
						})
					}
				}
			}
		}
		if r.URL.Path != "/json/list" {
			http.NotFound(w, r)
			return
		}
		wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/devtools/page/ABC"
		_, _ = w.Write([]byte(`[{"id":"ABC","type":"page","title":"T","url":"https://x/","webSocketDebuggerUrl":"` + wsURL + `"}]`))
	}))
	t.Cleanup(srv.Close)
	resetMaxCharsFlag(t)

	out := runCmd(t, "console", "ABC", "-s", "0.05", "--max-chars", "3", "--max-items", "1", "--api-url", srv.URL)
	var got struct {
		Messages []struct {
			Type       string `json:"type"`
			Text       string `json:"text"`
			Truncated  bool   `json:"truncated"`
			TotalChars int    `json:"total_chars"`
		} `json:"messages"`
		Truncated  bool `json:"truncated"`
		TotalItems int  `json:"total_items"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json %q: %v", out, err)
	}
	if len(got.Messages) != 1 || got.Messages[0].Text != "abc" ||
		!got.Messages[0].Truncated || got.Messages[0].TotalChars != 6 ||
		!got.Truncated || got.TotalItems != 2 {
		t.Fatalf("unexpected output: %s", out)
	}
}
