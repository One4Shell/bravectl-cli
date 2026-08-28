package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/output"
)

// browserInfo mirrors /json/version with the API's own field names, so the
// stdout shape is exactly what the endpoint returns (minus nothing).
type browserInfo struct {
	Browser              string `json:"Browser"`
	ProtocolVersion      string `json:"Protocol-Version"`
	UserAgent            string `json:"User-Agent"`
	V8Version            string `json:"V8-Version"`
	WebKitVersion        string `json:"WebKit-Version"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func init() {
	rootCmd.AddCommand(newBrowserCmd())
}

func newBrowserCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "browser",
		Short: "Show the debugged browser's version information",
		Long: "Show the debugged browser's version information (GET /json/version).\n\n" +
			"--json stdout shape (bare object, API field names):\n" +
			`  {"Browser":"Chrome/151.0.7922.173","Protocol-Version":"1.3","User-Agent":"...","V8-Version":"...","WebKit-Version":"...","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/browser/..."}` + "\n\n" +
			"Env: BRAVECTL_API_URL (default http://127.0.0.1:9222).\n" +
			"Exit codes: 0 success, 1 endpoint unreachable, 2 usage error.",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			cl := newClient()
			var info browserInfo
			if status, err := cl.Do("GET", "/json/version", nil, nil, &info); err != nil {
				die(httpErr("get browser version", status, err))
			}
			if jsonOut {
				return output.WriteJSON(info)
			}
			fmt.Printf("Browser:              %s\n", info.Browser)
			fmt.Printf("Protocol-Version:     %s\n", info.ProtocolVersion)
			fmt.Printf("User-Agent:           %s\n", info.UserAgent)
			fmt.Printf("V8-Version:           %s\n", info.V8Version)
			fmt.Printf("WebKit-Version:       %s\n", info.WebKitVersion)
			fmt.Printf("webSocketDebuggerUrl: %s\n", info.WebSocketDebuggerURL)
			return nil
		},
	}
	return cmd
}
