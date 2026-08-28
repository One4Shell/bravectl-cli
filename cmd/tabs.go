package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/output"
)

func init() {
	rootCmd.AddCommand(newTabsCmd())
}

func newTabsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tabs",
		Short: "List, open, close, and activate browser tabs",
		Long: "List, open, close, and activate browser tabs via the DevTools HTTP endpoints\n" +
			"(/json/list, /json/new, /json/close, /json/activate).",
	}
	cmd.AddCommand(newTabsListCmd(), newTabsNewCmd(), newTabsCloseCmd(), newTabsActivateCmd())
	return cmd
}

func newTabsListCmd() *cobra.Command {
	var typeFilter string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List targets (tabs) known to the debugger",
		Long: "List targets (tabs) known to the debugger (GET /json/list).\n\n" +
			"Targets are returned in the API's order (most recently used first).\n" +
			"--type filters by the CDP target type (e.g. page, browser_ui, service_worker).\n\n" +
			"--json stdout shape:\n" +
			`  {"items":[{"id":"27059E79DDC6C3A1222249D4A867AE9B","type":"page","title":"Example","url":"https://example.com/"}],"schema_version":1}` + "\n\n" +
			"Env: BRAVECTL_API_URL (default http://127.0.0.1:9222).\n" +
			"Exit codes: 0 success (including empty list), 1 endpoint unreachable, 2 usage error.",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			cl := newClient()
			targets, err := listTargets(cl)
			if err != nil {
				die(httpErr("list tabs", 0, err))
			}
			if typeFilter != "" {
				kept := targets[:0]
				for _, t := range targets {
					if t.Type == typeFilter {
						kept = append(kept, t)
					}
				}
				targets = kept
			}
			if jsonOut {
				return output.WriteJSON(output.Envelope{
					Items:         targets,
					SchemaVersion: 1,
				})
			}
			fmt.Println("id\ttype\ttitle\turl")
			for _, t := range targets {
				fmt.Printf("%s\t%s\t%s\t%s\n", t.ID, t.Type, t.Title, t.URL)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&typeFilter, "type", "", "filter by CDP target type (e.g. page)")
	return cmd
}

func newTabsNewCmd() *cobra.Command {
	var url string
	cmd := &cobra.Command{
		Use:   "new",
		Short: "Open a new tab at a URL",
		Long: "Open a new tab at a URL (PUT /json/new?url=..., GET fallback for old builds).\n\n" +
			"--json stdout shape (bare object):\n" +
			`  {"id":"27059E79DDC6C3A1222249D4A867AE9B","type":"page","title":"New Tab","url":"https://example.com/"}` + "\n\n" +
			"Env: BRAVECTL_API_URL (default http://127.0.0.1:9222).\n" +
			"Exit codes: 0 success, 1 runtime/API failure, 2 usage error.",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			cl := newClient()
			query := map[string]string{"url": url}
			var t Target
			status, err := cl.Do("PUT", "/json/new", query, nil, &t)
			if status == 405 { // pre-111 Chrome only accepts GET here
				status, err = cl.Do("GET", "/json/new", query, nil, &t)
			}
			if err != nil {
				die(httpErr("open tab", status, err))
			}
			if jsonOut {
				return output.WriteJSON(t)
			}
			fmt.Printf("%s\t%s\t%s\t%s\n", t.ID, t.Type, t.Title, t.URL)
			return nil
		},
	}
	cmd.Flags().StringVar(&url, "url", "", "URL to open in the new tab")
	_ = cmd.MarkFlagRequired("url")
	return cmd
}

func newTabsCloseCmd() *cobra.Command {
	var last bool
	cmd := &cobra.Command{
		Use:   "close [target]",
		Short: "Close a tab",
		Long: "Close a tab (GET /json/close/<id>).\n\n" +
			"<target> is a target ID or a URL/title substring; --last picks the most\n" +
			"recently used page tab when no target is given.\n\n" +
			"--json stdout shape (bare object):\n" +
			`  {"target_id":"27059E79DDC6C3A1222249D4A867AE9B","closed":true}` + "\n\n" +
			"Env: BRAVECTL_API_URL (default http://127.0.0.1:9222).\n" +
			"Exit codes: 0 success, 1 runtime/API failure (unknown target: not_found), 2 usage error.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			spec := ""
			if len(args) == 1 {
				spec = args[0]
			} else if last {
				spec = ""
			} else {
				return fmt.Errorf("provide a target or --last")
			}
			cl := newClient()
			t, err := resolveTarget(cl, spec)
			if err != nil {
				die(resolveErr("close tab", err))
			}
			if status, err := cl.Do("GET", "/json/close/"+t.ID, nil, nil, nil); err != nil {
				die(httpErr("close tab", status, err))
			}
			if jsonOut {
				return output.WriteJSON(struct {
					TargetID string `json:"target_id"`
					Closed   bool   `json:"closed"`
				}{TargetID: t.ID, Closed: true})
			}
			fmt.Printf("closed %s (%s)\n", t.ID, t.URL)
			return nil
		},
	}
	cmd.Flags().BoolVar(&last, "last", false, "close the most recently used page tab")
	return cmd
}

func newTabsActivateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "activate <target>",
		Short: "Bring a tab to the foreground",
		Long: "Bring a tab to the foreground (GET /json/activate/<id>).\n\n" +
			"<target> is a target ID or a URL/title substring.\n\n" +
			"--json stdout shape (bare object):\n" +
			`  {"target_id":"27059E79DDC6C3A1222249D4A867AE9B","activated":true}` + "\n\n" +
			"Env: BRAVECTL_API_URL (default http://127.0.0.1:9222).\n" +
			"Exit codes: 0 success, 1 runtime/API failure, 2 usage error.",
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			cl := newClient()
			t, err := resolveTarget(cl, args[0])
			if err != nil {
				die(resolveErr("activate tab", err))
			}
			if status, err := cl.Do("GET", "/json/activate/"+t.ID, nil, nil, nil); err != nil {
				die(httpErr("activate tab", status, err))
			}
			if jsonOut {
				return output.WriteJSON(struct {
					TargetID   string `json:"target_id"`
					Activated  bool   `json:"activated"`
				}{TargetID: t.ID, Activated: true})
			}
			fmt.Printf("activated %s (%s)\n", t.ID, t.URL)
			return nil
		},
	}
	return cmd
}

// resolveErr maps a target-resolution failure onto the contract.
func resolveErr(action string, err error) output.Err {
	if strings.Contains(err.Error(), "no target matches") || strings.Contains(err.Error(), "no page target") {
		return output.Err{Code: "not_found", Message: fmt.Sprintf("%s: %v", action, err)}
	}
	return httpErr(action, 0, err)
}
