package catalog_test

import (
	"testing"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/fact"
	"github.com/stretchr/testify/assert"
)

func TestAnnotateRequirementsCompatibility(t *testing.T) {
	for _, test := range []struct {
		name       string
		expression string
		want       catalog.CompatibilityStatus
	}{
		{"accepts wrapped CEL", "{{ target.memory.total_kib >= 4096 }}", catalog.CompatibilitySupported},
		{"accepts whitespace around a wrapper", " \n{{\n target.memory.total_kib >= 4096 \n}}\t", catalog.CompatibilitySupported},
		{"preserves false results with a wrapper", "{{target.memory.total_kib > 4096}}", catalog.CompatibilityUnsupported},
		{"preserves braces inside CEL strings", `{{ "}}" == "}}" }}`, catalog.CompatibilitySupported},
	} {
		t.Run(test.name, func(t *testing.T) {
			requirement := catalog.Requirement{Expression: test.expression}
			project := catalog.Project{Requirements: []catalog.Requirement{requirement}}
			targetFacts := &fact.TargetReport{Memory: fact.Memory{TotalKiB: 4096}}
			want := []catalog.ProjectWithCompatibility{{
				Project:       project,
				Compatibility: test.want,
				CheckedRequirements: []catalog.RequirementWithCompatibility{{
					Requirement: requirement, Compatibility: test.want,
				}},
			}}

			got := catalog.AnnotateRequirementsCompatibility(targetFacts, []catalog.Project{project})

			assert.Equal(t, want, got)
		})
	}

	t.Run("errors take precedence and do not skip later requirements", func(t *testing.T) {
		project := catalog.Project{Requirements: []catalog.Requirement{
			{Expression: "{{ false }}"}, {Expression: "{{ target. }}"}, {Expression: "{{ false }}"}, {Expression: "{{ true }}"},
		}}
		want := []catalog.RequirementWithCompatibility{
			{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilityUnsupported},
			{Requirement: project.Requirements[2], Compatibility: catalog.CompatibilityUnsupported},
			{Requirement: project.Requirements[3], Compatibility: catalog.CompatibilitySupported},
		}

		got := catalog.AnnotateRequirementsCompatibility(&fact.TargetReport{}, []catalog.Project{project})

		assert.Equal(t, catalog.CompatibilityError, got[0].Compatibility)
		assert.Equal(t, want, []catalog.RequirementWithCompatibility{got[0].CheckedRequirements[0], got[0].CheckedRequirements[2], got[0].CheckedRequirements[3]})
	})

	for _, test := range []struct {
		name       string
		expression string
		message    string
	}{
		{"rejects malformed CEL", "{{ target. }}", "compile CEL expression"},
		{"rejects non-boolean results", `{{ target.memory.total_kib }}`, "must return a boolean"},
		{"rejects unknown fields", `{{ target.memory.missing > 0 }}`, "compile CEL expression"},
		{"returns runtime errors", `{{ target.cpu[0].cores > 0 }}`, "evaluate CEL expression"},
		{"rejects unwrapped CEL", "target.memory.total_kib >= 4096", "must be wrapped in {{ ... }}"},
		{"rejects unwrapped boolean literals", "true", "must be wrapped in {{ ... }}"},
		{"rejects empty expressions", "", "must be wrapped in {{ ... }}"},
		{"rejects empty wrappers", "{{ }}", "compile CEL expression"},
		{"rejects an unclosed wrapper", "{{ true", "must be wrapped in {{ ... }}"},
		{"rejects an unmatched closing wrapper", "true }}", "must be wrapped in {{ ... }}"},
		{"rejects multiple placeholders", "{{ true }} {{ false }}", "compile CEL expression"},
		{"rejects nested wrappers", "{{ {{ true }} }}", "compile CEL expression"},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := catalog.Project{Requirements: []catalog.Requirement{{Expression: test.expression}}}
			targetFacts := &fact.TargetReport{}

			other := catalog.Project{Requirements: []catalog.Requirement{{Expression: "{{ false }}"}, {Expression: "{{ true }}"}}}
			got := catalog.AnnotateRequirementsCompatibility(targetFacts, []catalog.Project{project, other})

			assert.Equal(t, catalog.CompatibilityError, got[0].Compatibility)
			assert.Equal(t, catalog.CompatibilityError, got[0].CheckedRequirements[0].Compatibility)
			assert.Contains(t, got[0].CheckedRequirements[0].Error, test.message)
			assert.Equal(t, catalog.CompatibilityUnsupported, got[1].Compatibility)
			assert.Equal(t, catalog.CompatibilitySupported, got[1].CheckedRequirements[1].Compatibility)
		})
	}

	sve := catalog.Requirement{
		Description: new("SVE is enabled"),
		Expression:  `{{ target.cpu.exists(cpu, "sve" in cpu.features) }}`,
	}
	neon := catalog.Requirement{Expression: `{{ target.cpu.exists(cpu, "asimd" in cpu.features) }}`}
	remoteproc := catalog.Requirement{Expression: `{{ size(target.remoteproc) > 0 }}`}
	sveProcessors := []fact.CPU{{Features: []string{"sve"}}}
	neonProcessors := []fact.CPU{{Features: []string{"asimd"}}}
	remoteProcessors := []fact.RemoteProcessor{{Name: "m3"}}

	for _, test := range []struct {
		name                string
		features            []string
		requirements        []catalog.Requirement
		targetFacts         *fact.TargetReport
		compatibility       catalog.CompatibilityStatus
		requirementStatuses []catalog.CompatibilityStatus
	}{
		{
			name:          "ignores legacy features when there are no requirements",
			features:      []string{"SVE"},
			targetFacts:   &fact.TargetReport{},
			compatibility: catalog.CompatibilitySupported,
		},
		{
			name:                "supports passing requirements despite unsupported legacy features",
			features:            []string{"SVE"},
			requirements:        []catalog.Requirement{neon},
			targetFacts:         &fact.TargetReport{CPU: neonProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "rejects failing requirements despite supported legacy features",
			features:            []string{"NEON"},
			requirements:        []catalog.Requirement{sve},
			targetFacts:         &fact.TargetReport{CPU: neonProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "supports project requiring SVE when target has SVE",
			requirements:        []catalog.Requirement{sve},
			targetFacts:         &fact.TargetReport{CPU: sveProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when SVE is missing",
			requirements:        []catalog.Requirement{sve},
			targetFacts:         &fact.TargetReport{CPU: neonProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "supports project requiring NEON when target has NEON",
			requirements:        []catalog.Requirement{neon},
			targetFacts:         &fact.TargetReport{CPU: neonProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when NEON is missing",
			requirements:        []catalog.Requirement{neon},
			targetFacts:         &fact.TargetReport{CPU: sveProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project unsupported when remoteproc is required but absent",
			requirements:        []catalog.Requirement{remoteproc},
			targetFacts:         &fact.TargetReport{},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project supported when remoteproc is required and present",
			requirements:        []catalog.Requirement{remoteproc},
			targetFacts:         &fact.TargetReport{Remoteproc: remoteProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "supports project when every requirement is fulfilled",
			requirements:        []catalog.Requirement{sve, remoteproc},
			targetFacts:         &fact.TargetReport{CPU: sveProcessors, Remoteproc: remoteProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported, catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when only some requirements are fulfilled",
			requirements:        []catalog.Requirement{sve, remoteproc},
			targetFacts:         &fact.TargetReport{CPU: sveProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported, catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project unsupported when none of required features are present",
			requirements:        []catalog.Requirement{sve, remoteproc},
			targetFacts:         &fact.TargetReport{CPU: neonProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported, catalog.CompatibilityUnsupported},
		},
		{
			name:          "supports project with no requirements and does not mutate input",
			targetFacts:   &fact.TargetReport{},
			compatibility: catalog.CompatibilitySupported,
		},
		{
			name:          "leaves compatibility unknown when target facts are nil",
			compatibility: catalog.CompatibilityUnknown,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := catalog.Project{Name: "test-project", Features: test.features, Requirements: test.requirements}
			want := []catalog.ProjectWithCompatibility{{
				Project: project, Compatibility: test.compatibility,
			}}
			for i, status := range test.requirementStatuses {
				want[0].CheckedRequirements = append(want[0].CheckedRequirements, catalog.RequirementWithCompatibility{
					Requirement: test.requirements[i], Compatibility: status,
				})
			}

			got := catalog.AnnotateRequirementsCompatibility(test.targetFacts, []catalog.Project{project})

			assert.Equal(t, want, got)
		})
	}
}
