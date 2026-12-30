package main

import (
	"os"
	"strings"

	"github.com/arm/topo/internal/project"
	"github.com/spf13/cobra"
)

var topoCloneCmd = &cobra.Command{
	Use:   "clone <project-source> [<path>] [PARAMETER=VALUE ...]",
	Short: "Clone a Project",
	Long: `Clone a Project to the specified path.

The project-source argument uses scheme prefixes to specify the source type. The git: prefix is optional for git@host and https:// URLs.

Supply parameters as PARAMETER=VALUE arguments or answer interactive prompts. When you specify a target, Topo can use its hardware characteristics to resolve parameters you omit.`,
	Example: `  # Git repository
  topo clone git@github.com:user/repo.git
  topo clone https://github.com/user/repo.git#develop
  topo clone git:git@github.com:user/repo.git
  topo clone git:https://github.com/user/repo.git#main
  topo clone git:ubuntu@example.com:repo.git
  topo clone git:builder@host:tools/platform.git#v2

  # Local directory (must contain a Topo Project)
  topo clone dir:/path/to/project/folder
  topo clone dir:./relative/path

  # Will prompt for required parameters
  topo clone https://github.com/Arm-Examples/topo-welcome.git

  # Provide parameters explicitly
  topo clone https://github.com/Arm-Examples/topo-welcome.git GREETING_NAME="World"

  # With an explicit path
  topo clone https://github.com/Arm-Examples/topo-welcome.git my-demo GREETING_NAME="World"`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		src := args[0]

		projectSource, err := project.NewSource(src)
		if err != nil {
			return err
		}

		var path string
		var cliArgs []string
		if len(args) >= 2 && !strings.Contains(args[1], "=") {
			path = args[1]
			cliArgs = args[2:]
		} else {
			path, err = projectSource.GetName()
			if err != nil {
				return err
			}
			cliArgs = args[1:]
		}

		resolver, err := newConfigurationResolver(cmd, cliArgs, nil, os.Stdout)
		if err != nil {
			return err
		}

		return project.Clone(os.Stdout, path, projectSource, resolver)
	},
}

func init() {
	addTargetFlag(topoCloneCmd)
	addNoPromptFlag(topoCloneCmd)
	rootCmd.AddCommand(topoCloneCmd)
}
