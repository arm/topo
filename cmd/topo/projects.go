package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/output/views"
	"github.com/arm/topo/internal/runner"
	"github.com/arm/topo/internal/ssh"
	"github.com/spf13/cobra"
)

const sourceFlag = "source"

var projectsCmd = &cobra.Command{
	Use:     "projects",
	Aliases: []string{"templates"},
	Short:   "List available Topo Projects",
	RunE: func(cmd *cobra.Command, _ []string) error {
		cmd.SilenceUsage = true
		outputFormat := resolveOutput(cmd)

		ctx, cancel := contextWithTimeout(cmd)
		defer cancel()

		var projects []catalog.Project
		var err error
		source, err := cmd.Flags().GetString(sourceFlag)
		if err != nil {
			panic(fmt.Sprintf("internal error: %s flag not registered: %v", sourceFlag, err))
		}
		projects, err = catalog.ListProjectsFromURL(ctx, source)
		if err != nil {
			return err
		}

		var reports map[string]fact.Report
		if targetSelection, exists := lookupTarget(cmd); exists {
			r := runner.For(ssh.NewDestination(targetSelection.value))
			targetReports, err := collectTargetFacts(ctx, r)
			if err != nil {
				return err
			}
			reports = targetReports
		}

		projectsWithCompatibility, err := catalog.AnnotateCompatibility(reports, projects)
		if err != nil {
			return err
		}
		return views.Print(views.ProjectList(projectsWithCompatibility), os.Stdout, outputFormat)
	},
}

func collectTargetFacts(ctx context.Context, r runner.CommandRunner) (map[string]fact.Report, error) {
	reports := make(map[string]fact.Report)
	for _, name := range slices.Sorted(maps.Keys(fact.BuiltinTargetProviders)) {
		report, err := fact.BuiltinTargetProviders[name].Facts(ctx, r)
		if err != nil {
			return nil, fmt.Errorf("collecting %s facts: %w", name, err)
		}
		if err := report.Validate(); err != nil {
			return nil, fmt.Errorf("validating %s facts: %w", name, err)
		}
		reports[name] = report
	}
	return reports, nil
}

func init() {
	addTargetFlag(projectsCmd)
	addTimeoutFlag(projectsCmd, defaultTimeout)
	projectsCmd.Flags().StringP(sourceFlag, "s", catalog.DefaultCatalogURL, "where to source projects' data from")
	rootCmd.AddCommand(projectsCmd)
}
