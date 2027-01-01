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
	cfg          config.Config
	apiURL       string
	timeoutFlag  time.Duration
	maxCharsFlag int
	macrosFlag   string
)

var rootCmd = &cobra.Command{
	Use:   "bravectl",
	Short: "Control Brave via DevTools (CDP) on localhost:9222",
	Long: "Control a Brave instance started with --remote-debugging-port=9222 via the\n" +
		"Chrome DevTools Protocol.\n\n" +
		"Every command prints exactly one JSON object on stdout; errors are one JSON\n" +
		"object on stderr. Exit codes: 0 success, 1 runtime failure, 2 usage error.",
	SilenceUsage:       true,
	SilenceErrors:      true,
	Version:            version.Version,
	DisableSuggestions: true,
	CompletionOptions:  cobra.CompletionOptions{DisableDefaultCmd: true},
	RunE: func(cmd *cobra.Command, _ []string) error {
		return cmd.Help()
	},
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.PersistentFlags().StringVar(&apiURL, "api-url", "", "DevTools base URL (env: BRAVECTL_API_URL, default http://127.0.0.1:9222)")
	rootCmd.PersistentFlags().DurationVar(&timeoutFlag, "timeout", 0, "per-command timeout (default 30s)")
	rootCmd.PersistentFlags().IntVar(&maxCharsFlag, "max-chars", 0, "truncate large string fields to N chars (env: BRAVECTL_MAX_CHARS, default unlimited)")
	rootCmd.PersistentFlags().StringVar(&macrosFlag, "macros", "", "macro definitions file (env: BRAVECTL_MACROS)")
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
	if rootCmd.PersistentFlags().Changed("max-chars") {
		if maxCharsFlag > 0 {
			cfg.MaxChars = maxCharsFlag
		} else {
			cfg.MaxChars = 0
		}
	}
	if macrosFlag != "" {
		cfg.MacrosPath = macrosFlag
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
