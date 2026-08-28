package cmd

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/cdp"
	"github.com/bravectl/bravectl/internal/output"
)

const targetHelp = "<target> is optional: a target ID, a URL/title substring, or (default) the\nmost recently used page tab."

func init() {
	rootCmd.AddCommand(newPageCmd())
}

func newPageCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "page",
		Short: "Drive a page over the DevTools WebSocket (navigate, evaluate, capture)",
		Long: "Drive a page over the DevTools WebSocket (/devtools/page/<id>): navigate,\n" +
			"evaluate JavaScript, extract text or HTML, take screenshots, and capture\n" +
			"console output.",
	}
	cmd.AddCommand(
		newNavigateCmd(), newEvalCmd(), newTextCmd(),
		newHTMLCmd(), newScreenshotCmd(), newConsoleCmd(),
	)
	return cmd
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

// evalOnTarget resolves the target, dials, runs expr, and returns
// (target, conn, result) with the conn left open for further use.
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

func newNavigateCmd() *cobra.Command {
	var url string
	var wait bool
	cmd := &cobra.Command{
		Use:   "navigate [target]",
		Short: "Navigate a tab to a URL",
		Long: "Navigate a tab to a URL (Page.navigate). " + targetHelp + "\n\n" +
			"With --wait (default) the command also enables Page events and waits for\n" +
			"Page.loadEventFired, bounded by --timeout, then reads the final URL\n" +
			"(after redirects). If the load event does not arrive in time the command\n" +
			"still succeeds with \"loaded\": false.\n\n" +
			"--json stdout shape (bare object):\n" +
			`  {"target_id":"27059E79DDC6C3A1222249D4A867AE9B","url":"https://example.com/","frame_id":"27059E79DDC6C3A1222249D4A867AE9B","loader_id":"...","loaded":true,"final_url":"https://example.com/"}` + "\n\n" +
			"Exit codes: 0 success, 1 runtime/API failure (invalid URL: api_error), 2 usage error.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			spec := ""
			if len(args) == 1 {
				spec = args[0]
			}
			cl := newClient()
			t, err := resolveTarget(cl, spec)
			if err != nil {
				die(resolveErr("navigate", err))
			}
			conn := dialTarget(t)
			defer conn.Close()

			if err := conn.Call("Page.enable", nil, nil); err != nil {
				die(output.Err{Code: "api_error", Message: fmt.Sprintf("Page.enable: %v", err)})
			}
			var nav struct {
				FrameID   string `json:"frameId"`
				LoaderID  string `json:"loaderId"`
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
			if wait {
				if _, err := conn.WaitEvent("Page.loadEventFired", cfg.Timeout); err == nil {
					loaded = true
					res := evalOnConn(conn, "location.href", false)
					if res.Type == "string" {
						finalURL = stringValue(res)
					}
				}
			}

			if jsonOut {
				return output.WriteJSON(struct {
					TargetID string `json:"target_id"`
					URL      string `json:"url"`
					FrameID  string `json:"frame_id"`
					LoaderID string `json:"loader_id,omitempty"`
					Loaded   bool   `json:"loaded"`
					FinalURL string `json:"final_url,omitempty"`
				}{t.ID, url, nav.FrameID, nav.LoaderID, loaded, finalURL})
			}
			dst := url
			if finalURL != "" {
				dst = finalURL
			}
			fmt.Printf("navigated %s -> %s (loaded=%t)\n", t.ID, dst, loaded)
			return nil
		},
	}
	cmd.Flags().StringVar(&url, "url", "", "URL to navigate to")
	_ = cmd.MarkFlagRequired("url")
	cmd.Flags().BoolVar(&wait, "wait", true, "wait for the load event and report the final URL")
	return cmd
}

func newEvalCmd() *cobra.Command {
	var expr string
	var await bool
	cmd := &cobra.Command{
		Use:   "eval [target]",
		Short: "Evaluate a JavaScript expression in the page",
		Long: "Evaluate a JavaScript expression in the page (Runtime.evaluate,\n" +
			"returnByValue). " + targetHelp + "\n\n" +
			"--await waits for promises (awaitPromise). A thrown exception is a\n" +
			"failure: exit 1, code eval_error, message = exception text.\n\n" +
			"--json stdout shape (bare object; \"value\" carries the expression's\n" +
			"JSON value, omitted for undefined; NaN/Infinity/bigint are reported via\n" +
			"\"unserializable_value\"):\n" +
			`  {"target_id":"27059E79DDC6C3A1222249D4A867AE9B","expression":"1+1","type":"number","value":2}` + "\n" +
			`  {"target_id":"...","expression":"document.title","type":"string","value":"Example"}` + "\n\n" +
			"Exit codes: 0 success, 1 eval error or API failure, 2 usage error.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			spec := ""
			if len(args) == 1 {
				spec = args[0]
			}
			t, conn, res := evalOnTarget(spec, expr, await)
			defer conn.Close()
			if jsonOut {
				return output.WriteJSON(struct {
					TargetID            string          `json:"target_id"`
					Expression          string          `json:"expression"`
					Type                string          `json:"type"`
					Value               json.RawMessage `json:"value,omitempty"`
					UnserializableValue string          `json:"unserializable_value,omitempty"`
				}{t.ID, expr, res.Type, res.Value, res.UnserializableValue})
			}
			if len(res.Value) > 0 {
				fmt.Println(string(res.Value))
			} else if res.UnserializableValue != "" {
				fmt.Println(res.UnserializableValue)
			} else {
				fmt.Printf("(%s)\n", res.Type)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&expr, "expr", "", "JavaScript expression to evaluate")
	_ = cmd.MarkFlagRequired("expr")
	cmd.Flags().BoolVar(&await, "await", false, "await promises before returning")
	return cmd
}

func newTextCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "text [target]",
		Short: "Extract the visible text of a page",
		Long: "Extract the visible text of a page (document.body.innerText via\n" +
			"Runtime.evaluate). " + targetHelp + "\n\n" +
			"--json stdout shape (bare object):\n" +
			`  {"target_id":"27059E79DDC6C3A1222249D4A867AE9B","url":"https://example.com/","text":"Example Domain\n..."}` + "\n\n" +
			"Exit codes: 0 success, 1 runtime/API failure, 2 usage error.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			spec := ""
			if len(args) == 1 {
				spec = args[0]
			}
			t, conn, res := evalOnTarget(spec,
				`JSON.stringify({url: location.href, text: document.body ? document.body.innerText : ""})`, false)
			defer conn.Close()
			var payload struct {
				URL  string `json:"url"`
				Text string `json:"text"`
			}
			if err := json.Unmarshal([]byte(stringValue(res)), &payload); err != nil {
				die(output.Err{Code: "internal", Message: fmt.Sprintf("decode page text: %v", err)})
			}
			if jsonOut {
				return output.WriteJSON(struct {
					TargetID string `json:"target_id"`
					URL      string `json:"url"`
					Text     string `json:"text"`
				}{t.ID, payload.URL, payload.Text})
			}
			fmt.Print(payload.Text)
			if !strings.HasSuffix(payload.Text, "\n") {
				fmt.Println()
			}
			return nil
		},
	}
	return cmd
}

func newHTMLCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "html [target]",
		Short: "Extract the rendered HTML of a page",
		Long: "Extract the rendered HTML of a page (document.documentElement.outerHTML\n" +
			"via Runtime.evaluate). " + targetHelp + "\n\n" +
			"--json stdout shape (bare object):\n" +
			`  {"target_id":"27059E79DDC6C3A1222249D4A867AE9B","url":"https://example.com/","html":"<!DOCTYPE html><html>..."}` + "\n\n" +
			"Exit codes: 0 success, 1 runtime/API failure, 2 usage error.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			spec := ""
			if len(args) == 1 {
				spec = args[0]
			}
			t, conn, res := evalOnTarget(spec,
				`JSON.stringify({url: location.href, html: document.documentElement.outerHTML})`, false)
			defer conn.Close()
			var payload struct {
				URL  string `json:"url"`
				HTML string `json:"html"`
			}
			if err := json.Unmarshal([]byte(stringValue(res)), &payload); err != nil {
				die(output.Err{Code: "internal", Message: fmt.Sprintf("decode page html: %v", err)})
			}
			if jsonOut {
				return output.WriteJSON(struct {
					TargetID string `json:"target_id"`
					URL      string `json:"url"`
					HTML     string `json:"html"`
				}{t.ID, payload.URL, payload.HTML})
			}
			fmt.Println(payload.HTML)
			return nil
		},
	}
	return cmd
}

func newScreenshotCmd() *cobra.Command {
	var outPath, format string
	var quality int
	var fullPage bool
	cmd := &cobra.Command{
		Use:   "screenshot [target]",
		Short: "Capture a screenshot of a page",
		Long: "Capture a screenshot of a page (Page.captureScreenshot). " + targetHelp + "\n\n" +
			"The image is written to --out; the JSON document on stdout describes it\n" +
			"(never raw binary on stdout). --full-page uses captureBeyondViewport.\n\n" +
			"--json stdout shape (bare object):\n" +
			`  {"target_id":"27059E79DDC6C3A1222249D4A867AE9B","file":"shot.png","format":"png","full_page":false,"bytes":48213}` + "\n\n" +
			"Exit codes: 0 success, 1 runtime/API failure, 2 usage error.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			spec := ""
			if len(args) == 1 {
				spec = args[0]
			}
			if format != "png" && format != "jpeg" {
				return fmt.Errorf("--format must be png or jpeg")
			}
			cl := newClient()
			t, err := resolveTarget(cl, spec)
			if err != nil {
				die(resolveErr("screenshot", err))
			}
			conn := dialTarget(t)
			defer conn.Close()

			params := map[string]any{"format": format}
			if format == "jpeg" {
				if quality <= 0 {
					quality = 90
				}
				params["quality"] = quality
			}
			if fullPage {
				params["captureBeyondViewport"] = true
			}
			var shot struct {
				Data string `json:"data"`
			}
			if err := conn.Call("Page.captureScreenshot", params, &shot); err != nil {
				die(output.Err{Code: "api_error", Message: fmt.Sprintf("Page.captureScreenshot: %v", err)})
			}
			raw, err := base64.StdEncoding.DecodeString(shot.Data)
			if err != nil {
				die(output.Err{Code: "internal", Message: fmt.Sprintf("decode screenshot payload: %v", err)})
			}
			if err := os.WriteFile(outPath, raw, 0o644); err != nil {
				die(output.Err{Code: "internal", Message: fmt.Sprintf("write %s: %v", outPath, err)})
			}
			if jsonOut {
				return output.WriteJSON(struct {
					TargetID string `json:"target_id"`
					File     string `json:"file"`
					Format   string `json:"format"`
					FullPage bool   `json:"full_page"`
					Bytes    int    `json:"bytes"`
				}{t.ID, outPath, format, fullPage, len(raw)})
			}
			fmt.Printf("wrote %s (%d bytes, %s)\n", outPath, len(raw), format)
			return nil
		},
	}
	cmd.Flags().StringVar(&outPath, "out", "screenshot.png", "output image file")
	cmd.Flags().StringVar(&format, "format", "png", "image format: png or jpeg")
	cmd.Flags().IntVar(&quality, "quality", 0, "jpeg quality 1-100 (default 90)")
	cmd.Flags().BoolVar(&fullPage, "full-page", false, "capture the full scrollable page")
	return cmd
}

func newConsoleCmd() *cobra.Command {
	var seconds float64
	var level string
	cmd := &cobra.Command{
		Use:   "console [target]",
		Short: "Capture console output from a page",
		Long: "Capture console output from a page (Runtime.enable + event buffering).\n" +
			targetHelp + "\n\n" +
			"Attaches to the target and records new console messages for --seconds\n" +
			"(default 2). Messages produced before attachment are not available.\n" +
			"Types are the API's console method names (log, info, warning, error,\n" +
			"debug, ...) plus \"exception\" for uncaught exceptions. --level filters\n" +
			"by comma-separated types.\n\n" +
			"--json stdout shape:\n" +
			`  {"target_id":"27059E79DDC6C3A1222249D4A867AE9B","seconds":2,"messages":[{"type":"error","text":"Uncaught ReferenceError: x is not defined"}]}` + "\n\n" +
			"Exit codes: 0 success (including zero messages), 1 runtime/API failure, 2 usage error.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			spec := ""
			if len(args) == 1 {
				spec = args[0]
			}
			var levels map[string]bool
			if level != "" {
				levels = make(map[string]bool)
				for _, l := range strings.Split(level, ",") {
					levels[strings.TrimSpace(l)] = true
				}
			}
			cl := newClient()
			t, err := resolveTarget(cl, spec)
			if err != nil {
				die(resolveErr("console", err))
			}
			conn := dialTarget(t)
			defer conn.Close()

			if err := conn.Call("Runtime.enable", nil, nil); err != nil {
				die(output.Err{Code: "api_error", Message: fmt.Sprintf("Runtime.enable: %v", err)})
			}
			conn.Drain(secondsToDuration(seconds))

			messages := make([]cdp.ConsoleMessage, 0)
			for _, m := range conn.Console() {
				if levels == nil || levels[m.Type] {
					messages = append(messages, m)
				}
			}
			if jsonOut {
				return output.WriteJSON(struct {
					TargetID string                `json:"target_id"`
					Seconds  float64               `json:"seconds"`
					Messages []cdp.ConsoleMessage  `json:"messages"`
				}{t.ID, seconds, messages})
			}
			for _, m := range messages {
				fmt.Printf("%s\t%s\n", m.Type, m.Text)
			}
			return nil
		},
	}
	cmd.Flags().Float64Var(&seconds, "seconds", 2, "how long to listen for console messages")
	cmd.Flags().StringVar(&level, "level", "", "comma-separated types to keep (e.g. error,warning)")
	return cmd
}

func secondsToDuration(s float64) (d time.Duration) {
	if s <= 0 {
		s = 1
	}
	return time.Duration(s * float64(time.Second))
}
