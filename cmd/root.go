package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/bravectl/bravectl/internal/config"
	"github.com/bravectl/bravectl/internal/version"
)

var (
	cfg         config.Config
	apiURL      string
	timeoutFlag time.Duration
	jsonOut     bool
)

var rootCmd = &cobra.Command{
	Use:   "bravectl",
	Short: "Machine-readable CLI for Brave DevTools (CDP) on localhost:9222",
	Long: "Machine-readable CLI for Brave DevTools (CDP) on localhost:9222\n\n" +
		"Controls a Brave instance started with --remote-debugging-port=9222\n" +
		"via the Chrome DevTools Protocol. The endpoint needs no credentials.\n\n" +
		"Output contract: --json emits exactly one JSON document on stdout;\n" +
		"errors are structured on stderr; exit codes are 0 success, 1 runtime\n" +
		"failure, 2 usage error. Non-TTY output is always ANSI-free.",
	SilenceUsage:  true,
	SilenceErrors: true,
	Version:       version.Version,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.PersistentFlags().StringVar(&apiURL, "api-url", "", "DevTools base URL (env: BRAVECTL_API_URL, default http://127.0.0.1:9222)")
	rootCmd.PersistentFlags().DurationVar(&timeoutFlag, "timeout", 0, "per-command timeout (default 30s)")
	rootCmd.PersistentFlags().BoolVar(&jsonOut, "json", false, "emit machine-readable JSON on stdout")
}

// initConfig runs once before any command, applying flag > env > default.
func initConfig() {
	cfg = config.Defaults("BRAVECTL")
	if apiURL != "" {
		cfg.APIURL = apiURL
	}
	if timeoutFlag > 0 {
		cfg.Timeout = timeoutFlag
	}
}

// Execute runs the root command. Errors that reach this far are usage errors
// (exit 2); runtime/API failures exit 1 via internal/output.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
