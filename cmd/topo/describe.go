package main

import (
	"os"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/views"
	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/ssh"
	"github.com/spf13/cobra"
)

const describeAllFlag = "all"

var describeCmd = &cobra.Command{
	Use:   "describe",
	Short: "Describe the hardware characteristics of the target",
	Long:  "Show the target's CPUs, CPU features, total memory, remote processors, and Vulkan devices. Plain output includes fact paths that can be used in project requirements and parameter suggestions. JSON output always includes every CPU feature.",
	Args:  cobra.ExactArgs(0),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		outputFormat := resolveOutput(cmd)
		target, err := requireTarget(cmd)
		if err != nil {
			return err
		}

		r := runner.For(ssh.NewDestination(target.value))
		ctx, cancel := contextWithTimeout(cmd)
		defer cancel()
		report, err := fact.CollectTargetReport(ctx, r)
		if err != nil {
			return err
		}

		all, err := cmd.Flags().GetBool(describeAllFlag)
		if err != nil {
			return err
		}
		return views.Print(views.TargetDescription{
			Target:      report.AsTarget(),
			AllFeatures: all,
		}, os.Stdout, outputFormat)
	},
}

func init() {
	addTargetFlag(describeCmd)
	describeCmd.Flags().BoolP(describeAllFlag, "a", false, "show full details in plain output")
	addTimeoutFlag(describeCmd, defaultTimeout)
	rootCmd.AddCommand(describeCmd)
}
