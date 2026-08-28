package cmd

import (
	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/output"
)

func init() {
	rootCmd.AddCommand(newStatusCmd())
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Check the DevTools connection (ok + browser version)",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			cl := newClient()
			var info struct {
				Browser string `json:"Browser"`
			}
			if status, err := cl.Do("GET", "/json/version", nil, nil, &info); err != nil {
				die(httpErr("get browser version", status, err))
			}
			return output.WriteJSON(struct {
				OK      bool   `json:"ok"`
				Browser string `json:"browser"`
			}{true, info.Browser})
		},
	}
}
