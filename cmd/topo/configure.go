package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/arm/topo/internal/env"
	"github.com/arm/topo/internal/project"
	"github.com/spf13/cobra"
)

const outputFileFlag = "output-file"

var configureCmd = &cobra.Command{
	Use:   "configure [PARAMETER=VALUE ...]",
	Short: "Configure project parameters",
	Long: `Configure project parameters for the Topo project in the current directory.

By default, Topo uses compose.yaml in the current working directory, then compose.yml. Repeat -f to merge multiple Compose files in order.

Supply parameters as PARAMETER=VALUE arguments or answer interactive prompts. With --no-prompt or without an interactive terminal, Topo tries to resolve unspecified values automatically. If any required value is still missing, the command fails without writing changes.

By default, Topo saves changes to .env.topo beside the last Compose file, leaving unrelated entries and the Compose files unchanged.`,
	Example: `  # Will prompt for required parameters
  topo configure

  # Provide parameters explicitly
  topo configure GREETING_NAME="World"

  # Remove parameters explicitly
  topo configure --unset GREETING_NAME`,
	Args: cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true

		composeFiles, err := resolveComposeFilePaths(cmd)
		if err != nil {
			return err
		}
		envFiles, err := getEnvFiles(cmd)
		if err != nil {
			return err
		}

		outputPath, err := cmd.Flags().GetString(outputFileFlag)
		if err != nil {
			return err
		}
		if !cmd.Flags().Changed(outputFileFlag) {
			outputPath = filepath.Join(filepath.Dir(composeFiles[len(composeFiles)-1]), env.DefaultFilename)
		}

		unset, err := cmd.Flags().GetStringArray("unset")
		if err != nil {
			return err
		}

		resolver, err := newConfigurationResolver(cmd, args, unset, os.Stderr)
		if err != nil {
			return err
		}

		scope, err := project.BuildScope(composeFiles, "", envFiles)
		if err != nil {
			return err
		}
		changes, err := project.Configure(scope, resolver)
		if err != nil || changes == nil {
			return err
		}

		if outputPath == "-" {
			content, err := env.ToString(changes)
			if err != nil {
				return fmt.Errorf("failed to encode env file content: %w", err)
			}
			if _, err := fmt.Fprint(os.Stdout, content); err != nil {
				return fmt.Errorf("failed to write env file: %w", err)
			}
			return nil
		}
		return env.UpdateFile(outputPath, changes)
	},
}

func init() {
	addTargetFlag(configureCmd)
	configureCmd.Flags().StringArray("unset", nil, "remove a parameter from the output env file; repeat for multiple parameters")
	addNoPromptFlag(configureCmd)
	configureCmd.Flags().String(outputFileFlag, env.DefaultFilename, fmt.Sprintf("env file to update, preserving existing entries (default: %s beside the last Compose file). Use - to print resolved values to stdout", env.DefaultFilename))
	addComposeFileFlag(configureCmd)
	addEnvFileFlag(configureCmd)
	rootCmd.AddCommand(configureCmd)
}
