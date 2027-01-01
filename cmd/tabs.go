package cmd

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/output"
)

// tab is the trimmed tab shape used by `bravectl tabs`.
type tab struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// targetSpec returns the optional target argument, "" when absent.
func targetSpec(args []string) string {
	if len(args) == 1 {
		return args[0]
	}
	return ""
}

func init() {
	rootCmd.AddCommand(newTabsCmd(), newOpenCmd(), newCloseCmd(), newFocusCmd())
}

func newTabsCmd() *cobra.Command {
	var maxItems int
	cmd := &cobra.Command{
		Use:   "tabs",
		Short: "List open page tabs (most recently used first)",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			cl := newClient()
			targets, err := listTargets(cl)
			if err != nil {
				die(httpErr("list tabs", 0, err))
			}
			tabs := make([]tab, 0, len(targets))
			for _, t := range targets {
				if t.Type == "page" {
					tabs = append(tabs, tab{ID: t.ID, Title: t.Title, URL: t.URL})
				}
			}
			truncated := false
			total := 0
			if maxItems > 0 && len(tabs) > maxItems {
				total = len(tabs)
				tabs = tabs[:maxItems]
				truncated = true
			}
			return output.WriteJSON(struct {
				Tabs       []tab `json:"tabs"`
				Truncated  bool  `json:"truncated,omitempty"`
				TotalItems int   `json:"total_items,omitempty"`
			}{tabs, truncated, total})
		},
	}
	cmd.Flags().IntVar(&maxItems, "max-items", 0, "return at most N tabs (default unlimited)")
	return cmd
}

func newOpenCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "open URL",
		Short: "Open a new tab at URL",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			url := args[0]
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
			// Recent Chrome/Brave builds ignore ?url= on /json/new and open
			// about:blank, so navigate the fresh target explicitly and wait
			// for the load event before reporting the tab.
			finalURL := navigateTarget(t, url)
			return output.WriteJSON(struct {
				ID  string `json:"id"`
				URL string `json:"url"`
			}{t.ID, finalURL})
		},
	}
}

func newCloseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "close [target]",
		Short: "Close a tab (default: most recently used)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			cl := newClient()
			t, err := resolveTarget(cl, targetSpec(args))
			if err != nil {
				die(resolveErr("close tab", err))
			}
			if status, err := cl.Do("GET", "/json/close/"+t.ID, nil, nil, nil); err != nil {
				die(httpErr("close tab", status, err))
			}
			return output.WriteJSON(struct {
				Closed bool `json:"closed"`
			}{true})
		},
	}
}

func newFocusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "focus [target]",
		Short: "Bring a tab to the front (default: most recently used)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			cl := newClient()
			t, err := resolveTarget(cl, targetSpec(args))
			if err != nil {
				die(resolveErr("focus tab", err))
			}
			if status, err := cl.Do("GET", "/json/activate/"+t.ID, nil, nil, nil); err != nil {
				die(httpErr("focus tab", status, err))
			}
			return output.WriteJSON(struct {
				Focused bool `json:"focused"`
			}{true})
		},
	}
}

// resolveErr maps a target-resolution failure onto the contract.
func resolveErr(action string, err error) output.Err {
	if strings.Contains(err.Error(), "no target matches") || strings.Contains(err.Error(), "no page target") {
		return output.Err{Code: "not_found", Message: action + ": " + err.Error()}
	}
	return httpErr(action, 0, err)
}
