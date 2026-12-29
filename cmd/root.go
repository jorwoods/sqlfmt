package cmd

import (
	"fmt"
	"os"

	"github.com/jorwoods/sqlfmt/formatter"
	"github.com/spf13/cobra"
)

// Version is set at build time via -ldflags.
var Version = "dev"

// configPath is the --config flag: a config file to use instead of
// discovering one.
var configPath string

var rootCmd = &cobra.Command{
	Use:     "sqlfmt [file]",
	Short:   "Formats Snowflake SQL according to your style guide",
	Version: Version,
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		inputFile := args[0]
		data, err := os.ReadFile(inputFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
			os.Exit(1)
		}

		var cfg *formatter.Config
		if configPath != "" {
			cfg, err = formatter.LoadConfigFile(configPath)
		} else {
			cfg, err = formatter.LoadConfigFor(inputFile)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
			os.Exit(1)
		}

		// Format refuses rather than emit SQL that differs from the input;
		// print nothing to stdout then, so a redirect can't overwrite a file
		// with corrupted SQL.
		result, err := formatter.Format(string(data), cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", inputFile, err)
			os.Exit(1)
		}
		fmt.Println(result)
	},
}

func init() {
	rootCmd.Flags().StringVarP(&configPath, "config", "c", "",
		"config file to use instead of searching for sqlfmt.yaml near the file, the working directory, and the user config directory")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
