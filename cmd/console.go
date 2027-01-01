package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/cdp"
	"github.com/bravectl/bravectl/internal/output"
)

func init() {
	rootCmd.AddCommand(newConsoleCmd())
}

func newConsoleCmd() *cobra.Command {
	var seconds float64
	var level string
	var maxItems int
	cmd := &cobra.Command{
		Use:   "console [target]",
		Short: "Capture console messages for a few seconds",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			var levels map[string]bool
			if level != "" {
				levels = make(map[string]bool)
				for _, l := range strings.Split(level, ",") {
					levels[strings.TrimSpace(l)] = true
				}
			}
			cl := newClient()
			t, err := resolveTarget(cl, targetSpec(args))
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
					var total int
					m.Text, total, m.Truncated = output.TruncateRunes(m.Text, cfg.MaxChars)
					if m.Truncated {
						m.TotalChars = total
					} else {
						m.TotalChars = 0
					}
					messages = append(messages, m)
				}
			}
			totalItems := 0
			truncated := false
			if maxItems > 0 && len(messages) > maxItems {
				totalItems = len(messages)
				messages = messages[:maxItems]
				truncated = true
			}
			return output.WriteJSON(struct {
				Messages   []cdp.ConsoleMessage `json:"messages"`
				Truncated  bool                 `json:"truncated,omitempty"`
				TotalItems int                  `json:"total_items,omitempty"`
			}{messages, truncated, totalItems})
		},
	}
	cmd.Flags().Float64VarP(&seconds, "seconds", "s", 2, "how long to listen for console messages")
	cmd.Flags().StringVar(&level, "level", "", "comma-separated types to keep (e.g. error,warning)")
	cmd.Flags().IntVar(&maxItems, "max-items", 0, "return at most N messages (default unlimited)")
	return cmd
}

func secondsToDuration(s float64) (d time.Duration) {
	if s <= 0 {
		s = 1
	}
	return time.Duration(s * float64(time.Second))
}
