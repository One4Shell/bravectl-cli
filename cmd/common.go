package cmd

import (
	"fmt"
	"strings"

	"github.com/bravectl/bravectl/internal/cdp"
	"github.com/bravectl/bravectl/internal/client"
	"github.com/bravectl/bravectl/internal/output"
	"github.com/bravectl/bravectl/internal/version"
)

// Target is a CDP target as listed by /json/list. Field names match the API's
// own keys (id, type, title, url); the WebSocket URL is kept for internal use.
type Target struct {
	ID                  string `json:"id"`
	Type                string `json:"type"`
	Title               string `json:"title"`
	URL                 string `json:"url"`
	WebSocketDebuggerURL string `json:"-"`
}

// newClient builds the HTTP client from the resolved configuration.
func newClient() *client.Client {
	return newClientFor(cfg.APIURL)
}

// newClientFor is the test seam for newClient (same knobs, explicit URL).
func newClientFor(apiURL string) *client.Client {
	return client.New(client.Config{
		APIURL:    apiURL,
		Timeout:   cfg.Timeout,
		UserAgent: "bravectl/" + version.Version,
	})
}

// listTargets fetches /json/list and re-keys it into []Target.
func listTargets(cl *client.Client) ([]Target, error) {
	var raw []struct {
		ID                  string `json:"id"`
		Type                string `json:"type"`
		Title               string `json:"title"`
		URL                 string `json:"url"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if _, err := cl.Do("GET", "/json/list", nil, nil, &raw); err != nil {
		return nil, err
	}
	targets := make([]Target, 0, len(raw))
	for _, t := range raw {
		targets = append(targets, Target(t))
	}
	return targets, nil
}

// resolveTarget maps a user-supplied target spec to one target. Resolution
// order: exact target ID (case-insensitive), then first substring match on
// URL or title (case-insensitive), and with an empty spec the first target of
// type "page" (DevTools lists targets most-recently-used first).
func resolveTarget(cl *client.Client, spec string) (Target, error) {
	targets, err := listTargets(cl)
	if err != nil {
		return Target{}, err
	}
	if spec == "" {
		for _, t := range targets {
			if t.Type == "page" {
				return t, nil
			}
		}
		return Target{}, fmt.Errorf("no page target found")
	}
	for _, t := range targets {
		if strings.EqualFold(t.ID, spec) {
			return t, nil
		}
	}
	lower := strings.ToLower(spec)
	for _, t := range targets {
		if strings.Contains(strings.ToLower(t.URL), lower) ||
			strings.Contains(strings.ToLower(t.Title), lower) {
			return t, nil
		}
	}
	return Target{}, fmt.Errorf("no target matches %q", spec)
}

// dialTarget opens a CDP session to the resolved target.
func dialTarget(t Target) *cdp.Conn {
	if t.WebSocketDebuggerURL == "" {
		die(output.Err{Code: "unsupported",
			Message: fmt.Sprintf("target %s (type %q) has no debug WebSocket", t.ID, t.Type)})
	}
	conn, err := cdp.Dial(t.WebSocketDebuggerURL, cfg.Timeout)
	if err != nil {
		die(output.Err{Code: "network", Message: fmt.Sprintf("connect DevTools WebSocket: %v", err)})
	}
	return conn
}

// die emits the structured error (JSON on stderr in --json mode, plain text
// otherwise) and exits 1.
func die(e output.Err) {
	if jsonOut {
		output.Fail(e)
	}
	output.FailText(e.Code, e.Message)
}

// httpErr maps an HTTP client failure onto the structured-error contract.
func httpErr(action string, status int, err error) output.Err {
	msg := fmt.Sprintf("%s: %v", action, err)
	switch {
	case status == 404:
		return output.Err{Code: "not_found", Message: msg, HTTPStatus: status}
	case status == 0:
		return output.Err{Code: "network", Message: fmt.Sprintf(
			"%s: cannot reach DevTools endpoint at %s — is Brave running with --remote-debugging-port=9222?",
			action, cfg.APIURL), Details: map[string]any{"error": err.Error()}}
	default:
		return output.Err{Code: "api_error", Message: msg, HTTPStatus: status}
	}
}
