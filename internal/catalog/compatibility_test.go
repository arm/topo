package catalog_test

import (
	"testing"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/fact"
	"github.com/stretchr/testify/assert"
)

func TestAnnotateRequirementsCompatibility(t *testing.T) {
	for _, test := range []struct {
		name      string
		condition string
		want      catalog.CompatibilityStatus
	}{
		{"accepts wrapped CEL", "{{ target.memory.total_kib >= 4096 }}", catalog.CompatibilityStatusCompatible},
		{"accepts whitespace around a wrapper", " \n{{\n target.memory.total_kib >= 4096 \n}}\t", catalog.CompatibilityStatusCompatible},
		{"preserves false results with a wrapper", "{{target.memory.total_kib > 4096}}", catalog.CompatibilityStatusIncompatible},
		{"preserves braces inside CEL strings", `{{ "}}" == "}}" }}`, catalog.CompatibilityStatusCompatible},
	} {
		t.Run(test.name, func(t *testing.T) {
			requirement := catalog.Requirement{Condition: test.condition}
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
			{Condition: "{{ false }}"}, {Condition: "{{ target. }}"}, {Condition: "{{ false }}"}, {Condition: "{{ true }}"},
		}}
		want := []catalog.RequirementWithCompatibility{
			{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilityStatusIncompatible},
			{Requirement: project.Requirements[2], Compatibility: catalog.CompatibilityStatusIncompatible},
			{Requirement: project.Requirements[3], Compatibility: catalog.CompatibilityStatusCompatible},
		}

		got := catalog.AnnotateRequirementsCompatibility(&fact.TargetReport{}, []catalog.Project{project})

		assert.Equal(t, catalog.CompatibilityStatusError, got[0].Compatibility)
		assert.Equal(t, want, []catalog.RequirementWithCompatibility{got[0].CheckedRequirements[0], got[0].CheckedRequirements[2], got[0].CheckedRequirements[3]})
	})

	for _, test := range []struct {
		name      string
		condition string
		message   string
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
			project := catalog.Project{Requirements: []catalog.Requirement{{Condition: test.condition}}}
			targetFacts := &fact.TargetReport{}

			other := catalog.Project{Requirements: []catalog.Requirement{{Condition: "{{ false }}"}, {Condition: "{{ true }}"}}}
			got := catalog.AnnotateRequirementsCompatibility(targetFacts, []catalog.Project{project, other})

			assert.Equal(t, catalog.CompatibilityStatusError, got[0].Compatibility)
			assert.Equal(t, catalog.CompatibilityStatusError, got[0].CheckedRequirements[0].Compatibility)
			assert.Contains(t, got[0].CheckedRequirements[0].Error, test.message)
			assert.Equal(t, catalog.CompatibilityStatusIncompatible, got[1].Compatibility)
			assert.Equal(t, catalog.CompatibilityStatusCompatible, got[1].CheckedRequirements[1].Compatibility)
		})
	}

	sve := catalog.Requirement{
		Description: new("SVE is enabled"),
		Condition:   `{{ target.cpu.exists(cpu, "sve" in cpu.features) }}`,
	}
	neon := catalog.Requirement{Condition: `{{ target.cpu.exists(cpu, "asimd" in cpu.features) }}`}
	remoteproc := catalog.Requirement{Condition: `{{ size(target.remoteproc) > 0 }}`}
	sveProcessors := []fact.CPU{{Features: []string{"sve"}}}
	neonProcessors := []fact.CPU{{Features: []string{"asimd"}}}
	remoteProcessors := []fact.RemoteProcessor{{Name: "m3"}}

	for _, test := range []struct {
		name                string
		requirements        []catalog.Requirement
		targetFacts         *fact.TargetReport
		compatibility       catalog.CompatibilityStatus
		requirementStatuses []catalog.CompatibilityStatus
	}{
		{
			name:                "marks project compatible when required SVE is present",
			requirements:        []catalog.Requirement{sve},
			targetFacts:         &fact.TargetReport{CPU: sveProcessors},
			compatibility:       catalog.CompatibilityStatusCompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusCompatible},
		},
		{
			name:                "marks project incompatible when SVE is missing",
			requirements:        []catalog.Requirement{sve},
			targetFacts:         &fact.TargetReport{CPU: neonProcessors},
			compatibility:       catalog.CompatibilityStatusIncompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusIncompatible},
		},
		{
			name:                "marks project compatible when required NEON is present",
			requirements:        []catalog.Requirement{neon},
			targetFacts:         &fact.TargetReport{CPU: neonProcessors},
			compatibility:       catalog.CompatibilityStatusCompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusCompatible},
		},
		{
			name:                "marks project incompatible when NEON is missing",
			requirements:        []catalog.Requirement{neon},
			targetFacts:         &fact.TargetReport{CPU: sveProcessors},
			compatibility:       catalog.CompatibilityStatusIncompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusIncompatible},
		},
		{
			name:                "marks project incompatible when remoteproc is required but absent",
			requirements:        []catalog.Requirement{remoteproc},
			targetFacts:         &fact.TargetReport{},
			compatibility:       catalog.CompatibilityStatusIncompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusIncompatible},
		},
		{
			name:                "marks project compatible when remoteproc is required and present",
			requirements:        []catalog.Requirement{remoteproc},
			targetFacts:         &fact.TargetReport{Remoteproc: remoteProcessors},
			compatibility:       catalog.CompatibilityStatusCompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusCompatible},
		},
		{
			name:                "marks project compatible when every requirement is fulfilled",
			requirements:        []catalog.Requirement{sve, remoteproc},
			targetFacts:         &fact.TargetReport{CPU: sveProcessors, Remoteproc: remoteProcessors},
			compatibility:       catalog.CompatibilityStatusCompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusCompatible, catalog.CompatibilityStatusCompatible},
		},
		{
			name:                "marks project incompatible when only some requirements are fulfilled",
			requirements:        []catalog.Requirement{sve, remoteproc},
			targetFacts:         &fact.TargetReport{CPU: sveProcessors},
			compatibility:       catalog.CompatibilityStatusIncompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusCompatible, catalog.CompatibilityStatusIncompatible},
		},
		{
			name:                "marks project incompatible when none of required features are present",
			requirements:        []catalog.Requirement{sve, remoteproc},
			targetFacts:         &fact.TargetReport{CPU: neonProcessors},
			compatibility:       catalog.CompatibilityStatusIncompatible,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityStatusIncompatible, catalog.CompatibilityStatusIncompatible},
		},
		{
			name:          "marks project with no requirements compatible and does not mutate input",
			targetFacts:   &fact.TargetReport{},
			compatibility: catalog.CompatibilityStatusCompatible,
		},
		{
			name:          "leaves compatibility unknown when target facts are nil",
			compatibility: catalog.CompatibilityStatusUnknown,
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

			got := catalog.AnnotateRequirementsCompatibility(test.targetFacts, []catalog.Project{project})

			assert.Equal(t, want, got)
		})
	}
}
