package catalog_test

import (
	"testing"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/fact"
	"github.com/stretchr/testify/assert"
)

func TestAnnotateCompatibility(t *testing.T) {
	t.Run("errors take precedence and do not skip later requirements", func(t *testing.T) {
		project := catalog.Project{Requirements: []catalog.Requirement{
			{Expression: "false"}, {Expression: "facts."}, {Expression: "false"}, {Expression: "true"},
		}}
		want := []catalog.RequirementWithCompatibility{
			{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilityUnsupported},
			{Requirement: project.Requirements[2], Compatibility: catalog.CompatibilityUnsupported},
			{Requirement: project.Requirements[3], Compatibility: catalog.CompatibilitySupported},
		}

		got, err := catalog.AnnotateCompatibility(map[string]fact.Report{}, []catalog.Project{project})

		assert.NoError(t, err)
		assert.Equal(t, catalog.CompatibilityError, got[0].Compatibility)
		assert.Equal(t, want, []catalog.RequirementWithCompatibility{got[0].CheckedRequirements[0], got[0].CheckedRequirements[2], got[0].CheckedRequirements[3]})
	})

	for _, test := range []struct {
		name       string
		expression string
		message    string
	}{
		{"rejects malformed CEL", "facts.", "compile requirement"},
		{"rejects non-boolean results", `size(facts["target.memory"])`, "must return a boolean"},
		{"returns runtime errors", `facts["target.memory"]["missing"] > 0`, "evaluate requirement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := catalog.Project{Requirements: []catalog.Requirement{{Expression: test.expression}}}
			reports := map[string]fact.Report{"target.memory": {}}

			other := catalog.Project{Requirements: []catalog.Requirement{{Expression: "false"}, {Expression: "true"}}}
			got, err := catalog.AnnotateCompatibility(reports, []catalog.Project{project, other})

			assert.NoError(t, err)
			assert.Equal(t, catalog.CompatibilityError, got[0].Compatibility)
			assert.Equal(t, catalog.CompatibilityError, got[0].CheckedRequirements[0].Compatibility)
			assert.Contains(t, got[0].CheckedRequirements[0].Error, test.message)
			assert.Equal(t, catalog.CompatibilityUnsupported, got[1].Compatibility)
			assert.Equal(t, catalog.CompatibilitySupported, got[1].CheckedRequirements[1].Compatibility)
		})
	}

	t.Run("supports project requiring SVE when target has SVE", func(t *testing.T) {
		project := catalog.Project{
			Name: "sve-project",
			Requirements: []catalog.Requirement{
				{Description: new("SVE is enabled"), Expression: `facts["target.cpu"].exists(key, key.endsWith(".features.sve") && facts["target.cpu"][key] == true)`},
			},
		}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{
			"target.cpu": {"cpu0.features.sve": {Value: fact.Value{Type: "boolean", Boolean: true}}},
		}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{
				Project: project, Compatibility: catalog.CompatibilitySupported,
				CheckedRequirements: []catalog.RequirementWithCompatibility{{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilitySupported}},
			},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when SVE is missing", func(t *testing.T) {
		project := catalog.Project{Name: "sve-project", Requirements: []catalog.Requirement{{Expression: `facts["target.cpu"].exists(key, key.endsWith(".features.sve") && facts["target.cpu"][key] == true)`}}}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{
			"target.cpu": {"cpu0.features.asimd": {Value: fact.Value{Type: "boolean", Boolean: true}}},
		}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{
				Project: project, Compatibility: catalog.CompatibilityUnsupported,
				CheckedRequirements: []catalog.RequirementWithCompatibility{{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilityUnsupported}},
			},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("supports project requiring NEON when target has NEON", func(t *testing.T) {
		project := catalog.Project{Name: "neon-project", Requirements: []catalog.Requirement{{Expression: `facts["target.cpu"].exists(key, key.endsWith(".features.asimd") && facts["target.cpu"][key] == true)`}}}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{
			"target.cpu": {"cpu0.features.asimd": {Value: fact.Value{Type: "boolean", Boolean: true}}},
		}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{
				Project: project, Compatibility: catalog.CompatibilitySupported,
				CheckedRequirements: []catalog.RequirementWithCompatibility{{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilitySupported}},
			},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when NEON is missing", func(t *testing.T) {
		project := catalog.Project{Name: "neon-project", Requirements: []catalog.Requirement{{Expression: `facts["target.cpu"].exists(key, key.endsWith(".features.asimd") && facts["target.cpu"][key] == true)`}}}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{
			"target.cpu": {"cpu0.features.sve": {Value: fact.Value{Type: "boolean", Boolean: true}}},
		}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{
				Project: project, Compatibility: catalog.CompatibilityUnsupported,
				CheckedRequirements: []catalog.RequirementWithCompatibility{{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilityUnsupported}},
			},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when remoteproc is required but absent", func(t *testing.T) {
		project := catalog.Project{Name: "rp-project", Requirements: []catalog.Requirement{{Expression: `size(facts["target.remoteproc"]) > 0`}}}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{"target.remoteproc": {}}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{
				Project: project, Compatibility: catalog.CompatibilityUnsupported,
				CheckedRequirements: []catalog.RequirementWithCompatibility{{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilityUnsupported}},
			},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project supported when remoteproc is required and present", func(t *testing.T) {
		project := catalog.Project{Name: "rp-project", Requirements: []catalog.Requirement{{Expression: `size(facts["target.remoteproc"]) > 0`}}}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{
			"target.remoteproc": {"remoteproc0.name": {Value: fact.Value{Type: "string", Text: "m3"}}},
		}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{
				Project: project, Compatibility: catalog.CompatibilitySupported,
				CheckedRequirements: []catalog.RequirementWithCompatibility{{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilitySupported}},
			},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("supports project when every requirement is fulfilled", func(t *testing.T) {
		project := catalog.Project{Name: "multi-feature-project", Requirements: []catalog.Requirement{
			{Expression: `facts["target.cpu"].exists(key, key.endsWith(".features.sve") && facts["target.cpu"][key] == true)`},
			{Expression: `size(facts["target.remoteproc"]) > 0`},
		}}
		reports := map[string]fact.Report{
			"target.cpu":        {"cpu0.features.sve": {Value: fact.Value{Type: "boolean", Boolean: true}}},
			"target.remoteproc": {"remoteproc0.name": {Value: fact.Value{Type: "string", Text: "m3"}}},
		}
		want := []catalog.ProjectWithCompatibility{{
			Project: project, Compatibility: catalog.CompatibilitySupported,
			CheckedRequirements: []catalog.RequirementWithCompatibility{
				{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilitySupported},
				{Requirement: project.Requirements[1], Compatibility: catalog.CompatibilitySupported},
			},
		}}

		got, err := catalog.AnnotateCompatibility(reports, []catalog.Project{project})

		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when only some requirements are fulfilled", func(t *testing.T) {
		project := catalog.Project{Name: "multi-feature-project", Requirements: []catalog.Requirement{{Expression: `facts["target.cpu"].exists(key, key.endsWith(".features.sve") && facts["target.cpu"][key] == true)`}, {Expression: `size(facts["target.remoteproc"]) > 0`}}}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{
			"target.cpu":        {"cpu0.features.sve": {Value: fact.Value{Type: "boolean", Boolean: true}}},
			"target.remoteproc": {},
		}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{
				Project: project, Compatibility: catalog.CompatibilityUnsupported,
				CheckedRequirements: []catalog.RequirementWithCompatibility{
					{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilitySupported},
					{Requirement: project.Requirements[1], Compatibility: catalog.CompatibilityUnsupported},
				},
			},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when none of required features are present", func(t *testing.T) {
		project := catalog.Project{Name: "multi-feature-project", Requirements: []catalog.Requirement{{Expression: `facts["target.cpu"].exists(key, key.endsWith(".features.sve") && facts["target.cpu"][key] == true)`}, {Expression: `size(facts["target.remoteproc"]) > 0`}}}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{
			"target.cpu":        {"cpu0.features.asimd": {Value: fact.Value{Type: "boolean", Boolean: true}}},
			"target.remoteproc": {},
		}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{
				Project: project, Compatibility: catalog.CompatibilityUnsupported,
				CheckedRequirements: []catalog.RequirementWithCompatibility{
					{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilityUnsupported},
					{Requirement: project.Requirements[1], Compatibility: catalog.CompatibilityUnsupported},
				},
			},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("supports project with no requirements and does not mutate input", func(t *testing.T) {
		project := catalog.Project{Name: "plain"}
		projects := []catalog.Project{project}
		reports := map[string]fact.Report{}

		got, err := catalog.AnnotateCompatibility(reports, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilitySupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("leaves compatibility unknown when reports are nil", func(t *testing.T) {
		project := catalog.Project{Name: "plain"}
		projects := []catalog.Project{project}

		got, err := catalog.AnnotateCompatibility(nil, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilityUnknown},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})
}
