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
	Use:    "describe",
	Short:  "Describe the hardware characteristics of the target",
	Long:   "Show the target's CPUs, CPU features, total memory, remote processors, and Vulkan devices. JSON output always includes every CPU feature.",
	Hidden: true,
	Args:   cobra.ExactArgs(0),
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
			Target:            report.AsTarget(),
			AllFeatures:       all,
			VulkanUnavailable: report.Vulkan == nil,
		}, os.Stdout, outputFormat)
	},
}

func init() {
	addTargetFlag(describeCmd)
	describeCmd.Flags().BoolP(describeAllFlag, "a", false, "show full details in plain output")
	addTimeoutFlag(describeCmd, defaultTimeout)
	rootCmd.AddCommand(describeCmd)
}
