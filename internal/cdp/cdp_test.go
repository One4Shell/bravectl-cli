package cdp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fakeCDP spins up a WebSocket server speaking just enough CDP for the tests.
type fakeCDP struct {
	srv *httptest.Server
	url string
}

func newFakeCDP(t *testing.T, handler func(conn *websocket.Conn, msg wireMessage)) *fakeCDP {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var msg wireMessage
			if err := ws.ReadJSON(&msg); err != nil {
				return
			}
			handler(ws, msg)
		}
	}))
	t.Cleanup(srv.Close)
	return &fakeCDP{srv: srv, url: "ws" + strings.TrimPrefix(srv.URL, "http")}
}

func sendResult(ws *websocket.Conn, id int, result any) {
	b, _ := json.Marshal(result)
	_ = ws.WriteJSON(wireMessage{ID: id, Result: b})
}

func sendEvent(ws *websocket.Conn, method string, params any) {
	b, _ := json.Marshal(params)
	_ = ws.WriteJSON(wireMessage{Method: method, Params: b})
}

func TestCallRoundTripAndConsoleBuffering(t *testing.T) {
	fake := newFakeCDP(t, func(ws *websocket.Conn, msg wireMessage) {
		switch msg.Method {
		case "Page.enable":
			sendResult(ws, msg.ID, struct{}{})
			sendEvent(ws, "Runtime.consoleAPICalled", map[string]any{
				"type": "error",
				"args": []map[string]any{
					{"type": "string", "value": "boom"},
					{"type": "object", "description": "Error: boom"},
				},
			})
		case "Runtime.evaluate":
			sendResult(ws, msg.ID, map[string]any{
				"result": map[string]any{"type": "number", "value": 4},
			})
		}
	})
	conn, err := Dial(fake.url, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	if err := conn.Call("Page.enable", nil, nil); err != nil {
		t.Fatalf("Page.enable: %v", err)
	}
	var res EvalResult
	if err := conn.Call("Runtime.evaluate", map[string]any{"expression": "2+2"}, &res); err != nil {
		t.Fatalf("Runtime.evaluate: %v", err)
	}
	if res.Result.Type != "number" || string(res.Result.Value) != "4" {
		t.Fatalf("unexpected result: %+v", res.Result)
	}
	got := conn.Console()
	if len(got) != 1 || got[0].Type != "error" || got[0].Text != "boom Error: boom" {
		t.Fatalf("unexpected console buffer: %+v", got)
	}
}

func TestCallProtocolError(t *testing.T) {
	fake := newFakeCDP(t, func(ws *websocket.Conn, msg wireMessage) {
		_ = ws.WriteJSON(wireMessage{ID: msg.ID, Error: &wireError{Code: -32000, Message: "Cannot navigate to invalid URL"}})
	})
	conn, err := Dial(fake.url, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	err = conn.Call("Page.navigate", map[string]any{"url": "::bad::"}, nil)
	if err == nil || !strings.Contains(err.Error(), "Cannot navigate to invalid URL") {
		t.Fatalf("expected protocol error, got %v", err)
	}
}

func TestWaitEventTimeout(t *testing.T) {
	fake := newFakeCDP(t, func(ws *websocket.Conn, msg wireMessage) {
		sendResult(ws, msg.ID, struct{}{})
	})
	conn, err := Dial(fake.url, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	start := time.Now()
	_, werr := conn.WaitEvent("Page.loadEventFired", 50*time.Millisecond)
	if werr == nil {
		t.Fatal("expected timeout error")
	}
	if !IsTimeout(werr) {
		t.Fatalf("expected IsTimeout, got %v", werr)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("wait did not honor the deadline: %v", elapsed)
	}
}

func TestExceptionText(t *testing.T) {
	var d ExceptionDetails
	b := []byte(`{"text":"Uncaught","exception":{"type":"object","description":"ReferenceError: x is not defined\n    at <anonymous>:1:1"}}`)
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got := ExceptionText(d); got != "ReferenceError: x is not defined" {
		t.Fatalf("unexpected text: %q", got)
	}
}
