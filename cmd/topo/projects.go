package main

import (
	"fmt"
	"os"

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
			targetReports, err := fact.CollectTargetReports(ctx, r)
			if err != nil {
				return err
			}
			reports = targetReports
		}

		annotate := catalog.AnnotateFeatureCompatibility
		if experimentalFeaturesEnabled() {
			annotate = catalog.AnnotateCompatibility
		}
		projectsWithCompatibility, err := annotate(reports, projects)
		if err != nil {
			return err
		}
		return views.Print(views.ProjectList(projectsWithCompatibility), os.Stdout, outputFormat)
	},
}

func init() {
	addTargetFlag(projectsCmd)
	addTimeoutFlag(projectsCmd, defaultTimeout)
	projectsCmd.Flags().StringP(sourceFlag, "s", catalog.DefaultCatalogURL, "where to source projects' data from")
	rootCmd.AddCommand(projectsCmd)
}
