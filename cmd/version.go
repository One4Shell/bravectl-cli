package cmd

import (
	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/output"
	"github.com/bravectl/bravectl/internal/version"
)

func init() {
	rootCmd.AddCommand(newVersionCmd())
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the CLI version",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return output.WriteJSON(struct {
				Version string `json:"version"`
				Commit  string `json:"commit,omitempty"`
				Date    string `json:"date,omitempty"`
			}{version.Version, version.Commit, version.Date})
		},
	}
}
