package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/cdp"
	"github.com/bravectl/bravectl/internal/output"
)

func init() {
	rootCmd.AddCommand(newGoCmd(), newEvalCmd(), newTextCmd(), newHTMLCmd())
}

// evalOnConn runs Runtime.evaluate and maps failures onto the contract.
func evalOnConn(conn *cdp.Conn, expr string, await bool) cdp.RemoteObject {
	params := map[string]any{
		"expression":    expr,
		"returnByValue": true,
		"awaitPromise":  await,
	}
	var res cdp.EvalResult
	if err := conn.Call("Runtime.evaluate", params, &res); err != nil {
		die(output.Err{Code: "api_error", Message: fmt.Sprintf("Runtime.evaluate: %v", err)})
	}
	if res.ExceptionDetails != nil {
		die(output.Err{
			Code:    "eval_error",
			Message: cdp.ExceptionText(*res.ExceptionDetails),
			Details: map[string]any{"expression": expr},
		})
	}
	return res.Result
}

// evalOnTarget resolves the target, dials, and runs expr, leaving the conn
// open for further use.
func evalOnTarget(spec, expr string, await bool) (Target, *cdp.Conn, cdp.RemoteObject) {
	cl := newClient()
	t, err := resolveTarget(cl, spec)
	if err != nil {
		die(resolveErr("resolve target", err))
	}
	conn := dialTarget(t)
	return t, conn, evalOnConn(conn, expr, await)
}

// stringValue extracts a Go string from a returnByValue string RemoteObject.
func stringValue(o cdp.RemoteObject) string {
	var s string
	if err := json.Unmarshal(o.Value, &s); err != nil {
		die(output.Err{Code: "internal", Message: fmt.Sprintf("unexpected non-string result: %s", string(o.Value))})
	}
	return s
}

// navigateConn enables Page events, navigates, and waits for the load event
// (bounded by --timeout). Returns (loaded, finalURL); a missed load event is
// not an error.
func navigateConn(conn *cdp.Conn, url string) (bool, string) {
	if err := conn.Call("Page.enable", nil, nil); err != nil {
		die(output.Err{Code: "api_error", Message: fmt.Sprintf("Page.enable: %v", err)})
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	if err := conn.Call("Page.navigate", map[string]any{"url": url}, &nav); err != nil {
		die(output.Err{Code: "api_error", Message: fmt.Sprintf("Page.navigate: %v", err)})
	}
	if nav.ErrorText != "" {
		die(output.Err{Code: "api_error", Message: nav.ErrorText, Details: map[string]any{"url": url}})
	}
	loaded := false
	finalURL := ""
	if _, err := conn.WaitEvent("Page.loadEventFired", cfg.Timeout); err == nil {
		loaded = true
		res := evalOnConn(conn, "location.href", false)
		if res.Type == "string" {
			finalURL = stringValue(res)
		}
	}
	return loaded, finalURL
}

// navigateTarget dials t, navigates to url, and waits for the load event
// (used by `open`).
func navigateTarget(t Target, url string) string {
	conn := dialTarget(t)
	defer conn.Close()
	_, finalURL := navigateConn(conn, url)
	if finalURL == "" {
		return url
	}
	return finalURL
}

// twoArgs splits [target] ARG into (targetSpec, arg); with one arg the target
// is omitted and the arg is the value itself.
func twoArgs(args []string) (spec, arg string) {
	if len(args) == 2 {
		return args[0], args[1]
	}
	return "", args[0]
}

func newGoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "go [target] URL",
		Short: "Navigate a tab to URL and wait for the load event",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			spec, url := twoArgs(args)
			cl := newClient()
			t, err := resolveTarget(cl, spec)
			if err != nil {
				die(resolveErr("navigate", err))
			}
			conn := dialTarget(t)
			defer conn.Close()
			loaded, finalURL := navigateConn(conn, url)
			return output.WriteJSON(struct {
				URL      string `json:"url"`
				FinalURL string `json:"final_url,omitempty"`
				Loaded   bool   `json:"loaded"`
			}{url, finalURL, loaded})
		},
	}
}

func newEvalCmd() *cobra.Command {
	var await bool
	cmd := &cobra.Command{
		Use:   "eval [target] EXPR",
		Short: "Evaluate a JavaScript expression in a tab",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			spec, expr := twoArgs(args)
			_, conn, res := evalOnTarget(spec, expr, await)
			defer conn.Close()
			value := res.Value
			truncated := false
			totalChars := 0
			if cfg.MaxChars > 0 && res.Type == "string" && len(value) > 0 {
				var s string
				if json.Unmarshal(value, &s) == nil {
					var total int
					s, total, truncated = output.TruncateRunes(s, cfg.MaxChars)
					if truncated {
						b, err := json.Marshal(s)
						if err != nil {
							die(output.Err{Code: "internal", Message: fmt.Sprintf("encode truncated eval result: %v", err)})
						}
						value = b
						totalChars = total
					}
				}
			}
			return output.WriteJSON(struct {
				Type                string          `json:"type"`
				Value               json.RawMessage `json:"value,omitempty"`
				UnserializableValue string          `json:"unserializable_value,omitempty"`
				Truncated           bool            `json:"truncated,omitempty"`
				TotalChars          int             `json:"total_chars,omitempty"`
			}{res.Type, value, res.UnserializableValue, truncated, totalChars})
		},
	}
	cmd.Flags().BoolVar(&await, "await", false, "await promises before returning")
	return cmd
}

func newTextCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "text [target]",
		Short: "Get the visible text of a page",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			_, conn, res := evalOnTarget(targetSpec(args),
				`document.body ? document.body.innerText : ""`, false)
			defer conn.Close()
			text, total, truncated := output.TruncateRunes(stringValue(res), cfg.MaxChars)
			if !truncated {
				total = 0
			}
			return output.WriteJSON(struct {
				Text       string `json:"text"`
				Truncated  bool   `json:"truncated,omitempty"`
				TotalChars int    `json:"total_chars,omitempty"`
			}{text, truncated, total})
		},
	}
}

func newHTMLCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "html [target]",
		Short: "Get the rendered HTML of a page",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			_, conn, res := evalOnTarget(targetSpec(args),
				`document.documentElement.outerHTML`, false)
			defer conn.Close()
			html, total, truncated := output.TruncateRunes(stringValue(res), cfg.MaxChars)
			if !truncated {
				total = 0
			}
			return output.WriteJSON(struct {
				HTML       string `json:"html"`
				Truncated  bool   `json:"truncated,omitempty"`
				TotalChars int    `json:"total_chars,omitempty"`
			}{html, truncated, total})
		},
	}
}
