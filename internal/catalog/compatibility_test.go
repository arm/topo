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

		got := catalog.AnnotateCompatibility(map[string]fact.Report{}, []catalog.Project{project})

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
			got := catalog.AnnotateCompatibility(reports, []catalog.Project{project, other})

			assert.Equal(t, catalog.CompatibilityError, got[0].Compatibility)
			assert.Equal(t, catalog.CompatibilityError, got[0].CheckedRequirements[0].Compatibility)
			assert.Contains(t, got[0].CheckedRequirements[0].Error, test.message)
			assert.Equal(t, catalog.CompatibilityUnsupported, got[1].Compatibility)
			assert.Equal(t, catalog.CompatibilitySupported, got[1].CheckedRequirements[1].Compatibility)
		})
	}

	sve := catalog.Requirement{
		Description: new("SVE is enabled"),
		Expression:  `facts["target.cpu"].exists(key, key.endsWith(".features.sve") && facts["target.cpu"][key] == true)`,
	}
	neon := catalog.Requirement{Expression: `facts["target.cpu"].exists(key, key.endsWith(".features.asimd") && facts["target.cpu"][key] == true)`}
	remoteproc := catalog.Requirement{Expression: `size(facts["target.remoteproc"]) > 0`}
	sveReport := fact.Report{"cpu0.features.sve": {Value: fact.Value{Type: "boolean", Boolean: true}}}
	neonReport := fact.Report{"cpu0.features.asimd": {Value: fact.Value{Type: "boolean", Boolean: true}}}
	remoteprocReport := fact.Report{"remoteproc0.name": {Value: fact.Value{Type: "string", Text: "m3"}}}

	for _, test := range []struct {
		name                string
		requirements        []catalog.Requirement
		reports             map[string]fact.Report
		compatibility       catalog.CompatibilityStatus
		requirementStatuses []catalog.CompatibilityStatus
	}{
		{
			name:                "supports project requiring SVE when target has SVE",
			requirements:        []catalog.Requirement{sve},
			reports:             map[string]fact.Report{"target.cpu": sveReport},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when SVE is missing",
			requirements:        []catalog.Requirement{sve},
			reports:             map[string]fact.Report{"target.cpu": neonReport},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "supports project requiring NEON when target has NEON",
			requirements:        []catalog.Requirement{neon},
			reports:             map[string]fact.Report{"target.cpu": neonReport},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when NEON is missing",
			requirements:        []catalog.Requirement{neon},
			reports:             map[string]fact.Report{"target.cpu": sveReport},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project unsupported when remoteproc is required but absent",
			requirements:        []catalog.Requirement{remoteproc},
			reports:             map[string]fact.Report{"target.remoteproc": {}},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project supported when remoteproc is required and present",
			requirements:        []catalog.Requirement{remoteproc},
			reports:             map[string]fact.Report{"target.remoteproc": remoteprocReport},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "supports project when every requirement is fulfilled",
			requirements:        []catalog.Requirement{sve, remoteproc},
			reports:             map[string]fact.Report{"target.cpu": sveReport, "target.remoteproc": remoteprocReport},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported, catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when only some requirements are fulfilled",
			requirements:        []catalog.Requirement{sve, remoteproc},
			reports:             map[string]fact.Report{"target.cpu": sveReport, "target.remoteproc": {}},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported, catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project unsupported when none of required features are present",
			requirements:        []catalog.Requirement{sve, remoteproc},
			reports:             map[string]fact.Report{"target.cpu": neonReport, "target.remoteproc": {}},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported, catalog.CompatibilityUnsupported},
		},
		{
			name:          "supports project with no requirements and does not mutate input",
			reports:       map[string]fact.Report{},
			compatibility: catalog.CompatibilitySupported,
		},
		{
			name:          "leaves compatibility unknown when reports are nil",
			compatibility: catalog.CompatibilityUnknown,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := catalog.Project{Name: "test-project", Requirements: test.requirements}
			want := []catalog.ProjectWithCompatibility{{
				Project: project, Compatibility: test.compatibility,
			}}
			for i, status := range test.requirementStatuses {
				want[0].CheckedRequirements = append(want[0].CheckedRequirements, catalog.RequirementWithCompatibility{
					Requirement: test.requirements[i], Compatibility: status,
				})
			}

			got := catalog.AnnotateCompatibility(test.reports, []catalog.Project{project})

			assert.Equal(t, want, got)
		})
	}
}
