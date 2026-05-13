package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
)

// Persistent flag values. Populated by Cobra before any RunE.
var (
	flagJSON    bool
	flagCompact bool
	flagBaseURL string
	flagToken   string
)

var rootCmd = &cobra.Command{
	Use:           "analytics-cli",
	Short:         "Analytics CLI for LinkedIn content performance",
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if cmd.Name() == "help" {
			return nil
		}
		// Pull the token from env only when the user did not explicitly
		// pass --token. Registering the flag itself with an env-derived
		// default would leak the secret into `--help` output.
		if !cmd.Flags().Changed("token") {
			if env := os.Getenv("ANALYTICS_API_TOKEN"); env != "" {
				flagToken = env
			}
		}
		if flagToken == "" {
			fmt.Fprintln(os.Stderr, "Set $env:ANALYTICS_API_TOKEN to the value of API_SECRET_TOKEN from the backend's .env.local")
			return &cliexit.Error{Code: cliexit.BadInput}
		}
		return nil
	},
}

func init() {
	defaultBaseURL := os.Getenv("ANALYTICS_API_URL")
	if defaultBaseURL == "" {
		defaultBaseURL = "http://localhost:3000"
	}

	rootCmd.PersistentFlags().BoolVar(&flagJSON, "json", false, "force JSON output even when stdout is a TTY")
	rootCmd.PersistentFlags().BoolVar(&flagCompact, "compact", false, "compact output (no extra padding; minified JSON when --json)")
	rootCmd.PersistentFlags().StringVar(&flagBaseURL, "base-url", defaultBaseURL, "backend base URL (env: ANALYTICS_API_URL)")
	// Default kept empty so `--help` never echoes a real secret. The env var
	// ANALYTICS_API_TOKEN is consulted by PersistentPreRunE when --token is
	// not explicitly set.
	rootCmd.PersistentFlags().StringVar(&flagToken, "token", "", "API token (env: ANALYTICS_API_TOKEN); never logged")
}

// Execute runs the root command. main() translates any returned error into
// a process exit code.
func Execute() error {
	return rootCmd.Execute()
}

// newClient is the single place subcommands construct an API client. Centralized
// so every command gets the same auth + base-url wiring.
func newClient() (*apiclient.Client, error) {
	return apiclient.New(flagBaseURL, flagToken)
}
