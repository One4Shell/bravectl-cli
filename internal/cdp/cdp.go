// Package cdp implements a minimal, synchronous Chrome DevTools Protocol
// client over the /devtools/page/<id> WebSocket endpoint. It is designed for
// one-shot CLI usage: send commands, wait for their responses, and buffer
// console events seen along the way.
package cdp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// ConsoleMessage is one buffered console entry, flattened from
// Runtime.consoleAPICalled or Runtime.exceptionThrown for machine consumption.
type ConsoleMessage struct {
	Type       string `json:"type"`
	Text       string `json:"text"`
	Truncated  bool   `json:"truncated,omitempty"`
	TotalChars int    `json:"total_chars,omitempty"`
}

// RemoteObject is the subset of the CDP Runtime.RemoteObject shape used here.
type RemoteObject struct {
	Type                string          `json:"type"`
	Subtype             string          `json:"subtype"`
	ClassName           string          `json:"className"`
	Value               json.RawMessage `json:"value"`
	UnserializableValue string          `json:"unserializableValue"`
	Description         string          `json:"description"`
	ObjectID            string          `json:"objectId"`
}

// ExceptionDetails is the subset of CDP Runtime.ExceptionDetails used here.
type ExceptionDetails struct {
	Text      string `json:"text"`
	Exception *struct {
		Type        string `json:"type"`
		Description string `json:"description"`
		Value       any    `json:"value"`
	} `json:"exception"`
}

// ExceptionText renders d as a single human-readable line.
func ExceptionText(d ExceptionDetails) string {
	if d.Exception != nil {
		if d.Exception.Description != "" {
			return firstLine(d.Exception.Description)
		}
		if d.Exception.Value != nil {
			return fmt.Sprintf("%v", d.Exception.Value)
		}
	}
	return d.Text
}

// EvalResult is the response shape of Runtime.evaluate.
type EvalResult struct {
	Result           RemoteObject      `json:"result"`
	ExceptionDetails *ExceptionDetails `json:"exceptionDetails"`
}

type wireError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *wireError) Error() string {
	return fmt.Sprintf("cdp error %d: %s", e.Code, e.Message)
}

type wireMessage struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *wireError      `json:"error"`
}

// Conn is a single CDP WebSocket session.
type Conn struct {
	ws      *websocket.Conn
	nextID  int
	console []ConsoleMessage
	timeout time.Duration
}

// Dial opens a CDP session to wsURL (a target's webSocketDebuggerUrl).
func Dial(wsURL string, timeout time.Duration) (*Conn, error) {
	d := &websocket.Dialer{HandshakeTimeout: timeout}
	ws, _, err := d.Dial(wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("websocket dial: %w", err)
	}
	return &Conn{ws: ws, timeout: timeout}, nil
}

// Close terminates the session.
func (c *Conn) Close() error { return c.ws.Close() }

// Console returns the console messages buffered so far (in arrival order).
func (c *Conn) Console() []ConsoleMessage { return c.console }

// Call sends one CDP command and waits for its response, buffering any
// console events that arrive meanwhile. result, when non-nil, receives the
// decoded "result" member.
func (c *Conn) Call(method string, params any, result any) error {
	c.nextID++
	id := c.nextID
	payload := struct {
		ID     int    `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params,omitempty"`
	}{ID: id, Method: method, Params: params}
	c.ws.SetWriteDeadline(time.Now().Add(c.timeout))
	if err := c.ws.WriteJSON(payload); err != nil {
		return fmt.Errorf("websocket write %s: %w", method, err)
	}
	deadline := time.Now().Add(c.timeout)
	for {
		msg, err := c.read(deadline)
		if err != nil {
			return fmt.Errorf("websocket read while awaiting %s: %w", method, err)
		}
		if msg.ID != id {
			continue // stray response, ignore
		}
		if msg.Error != nil {
			return msg.Error
		}
		if result != nil && len(msg.Result) > 0 {
			if err := json.Unmarshal(msg.Result, result); err != nil {
				return fmt.Errorf("decode %s result: %w", method, err)
			}
		}
		return nil
	}
}

// WaitEvent blocks until an event with the given method arrives (or the
// timeout expires). Console events seen while waiting are buffered.
func (c *Conn) WaitEvent(method string, timeout time.Duration) (json.RawMessage, error) {
	deadline := time.Now().Add(timeout)
	for {
		msg, err := c.read(deadline)
		if err != nil {
			return nil, err
		}
		if msg.Method == method {
			return msg.Params, nil
		}
	}
}

// Drain reads events until d elapses, buffering console messages. It returns
// early on any read error (including timeout, which terminates it normally).
func (c *Conn) Drain(d time.Duration) {
	deadline := time.Now().Add(d)
	for {
		if _, err := c.read(deadline); err != nil {
			return
		}
	}
}

// read reads one message, extending nothing, and buffers console events.
func (c *Conn) read(deadline time.Time) (wireMessage, error) {
	c.ws.SetReadDeadline(deadline)
	var msg wireMessage
	if err := c.ws.ReadJSON(&msg); err != nil {
		return msg, err
	}
	c.bufferConsole(msg)
	return msg, nil
}

func (c *Conn) bufferConsole(msg wireMessage) {
	switch msg.Method {
	case "Runtime.consoleAPICalled":
		var ev struct {
			Type string         `json:"type"`
			Args []RemoteObject `json:"args"`
		}
		if json.Unmarshal(msg.Params, &ev) != nil {
			return
		}
		parts := make([]string, 0, len(ev.Args))
		for _, a := range ev.Args {
			parts = append(parts, ArgText(a))
		}
		c.console = append(c.console, ConsoleMessage{Type: ev.Type, Text: strings.Join(parts, " ")})
	case "Runtime.exceptionThrown":
		var ev struct {
			Details ExceptionDetails `json:"exceptionDetails"`
		}
		if json.Unmarshal(msg.Params, &ev) != nil {
			return
		}
		c.console = append(c.console, ConsoleMessage{Type: "exception", Text: ExceptionText(ev.Details)})
	}
}

// ArgText renders a console argument as plain text.
func ArgText(o RemoteObject) string {
	if len(o.Value) > 0 && o.Value[0] == '"' {
		var s string
		if json.Unmarshal(o.Value, &s) == nil {
			return s
		}
	}
	if o.Description != "" {
		return o.Description
	}
	if len(o.Value) > 0 {
		return string(o.Value)
	}
	if o.UnserializableValue != "" {
		return o.UnserializableValue
	}
	return o.Type
}

// IsTimeout reports whether err is a deadline/timeout condition, used to tell
// "event never arrived in time" apart from a broken connection.
func IsTimeout(err error) bool {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
