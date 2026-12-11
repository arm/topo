package catalog_test

import (
	"testing"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/target"
	"github.com/stretchr/testify/assert"
)

func TestAnnotateCompatibility(t *testing.T) {
	t.Run("errors take precedence and do not skip later requirements", func(t *testing.T) {
		project := catalog.Project{Requirements: []catalog.Requirement{
			{Expression: "false"}, {Expression: "target."}, {Expression: "false"}, {Expression: "true"},
		}}
		want := []catalog.RequirementWithCompatibility{
			{Requirement: project.Requirements[0], Compatibility: catalog.CompatibilityUnsupported},
			{Requirement: project.Requirements[2], Compatibility: catalog.CompatibilityUnsupported},
			{Requirement: project.Requirements[3], Compatibility: catalog.CompatibilitySupported},
		}

		got := catalog.AnnotateCompatibility(evaluatorForTarget(&target.Target{}), []catalog.Project{project})

		assert.Equal(t, catalog.CompatibilityError, got[0].Compatibility)
		assert.Equal(t, want, []catalog.RequirementWithCompatibility{got[0].CheckedRequirements[0], got[0].CheckedRequirements[2], got[0].CheckedRequirements[3]})
	})

	for _, test := range []struct {
		name       string
		expression string
		message    string
	}{
		{"rejects malformed CEL", "target.", "compile requirement"},
		{"rejects non-boolean results", `target["memory"]["total"]`, "must return a boolean"},
		{"returns runtime errors", `target["memory"]["missing"] > 0`, "evaluate requirement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := catalog.Project{Requirements: []catalog.Requirement{{Expression: test.expression}}}
			evaluate := evaluatorForTarget(&target.Target{})

			other := catalog.Project{Requirements: []catalog.Requirement{{Expression: "false"}, {Expression: "true"}}}
			got := catalog.AnnotateCompatibility(evaluate, []catalog.Project{project, other})

			assert.Equal(t, catalog.CompatibilityError, got[0].Compatibility)
			assert.Equal(t, catalog.CompatibilityError, got[0].CheckedRequirements[0].Compatibility)
			assert.Contains(t, got[0].CheckedRequirements[0].Error, test.message)
			assert.Equal(t, catalog.CompatibilityUnsupported, got[1].Compatibility)
			assert.Equal(t, catalog.CompatibilitySupported, got[1].CheckedRequirements[1].Compatibility)
		})
	}

	sve := catalog.Requirement{
		Description: new("SVE is enabled"),
		Expression:  `target["cpu"].exists(cpu, "sve" in cpu["features"])`,
	}
	neon := catalog.Requirement{Expression: `target["cpu"].exists(cpu, "asimd" in cpu["features"])`}
	remoteproc := catalog.Requirement{Expression: `size(target["remoteproc"]) > 0`}
	sveProcessors := []target.CPU{{Features: []string{"sve"}}}
	neonProcessors := []target.CPU{{Features: []string{"asimd"}}}
	remoteProcessors := []target.RemoteProcessor{{Name: "m3"}}

	for _, test := range []struct {
		name                string
		requirements        []catalog.Requirement
		target              *target.Target
		compatibility       catalog.CompatibilityStatus
		requirementStatuses []catalog.CompatibilityStatus
	}{
		{
			name:                "supports project requiring SVE when target has SVE",
			requirements:        []catalog.Requirement{sve},
			target:              &target.Target{CPU: sveProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when SVE is missing",
			requirements:        []catalog.Requirement{sve},
			target:              &target.Target{CPU: neonProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "supports project requiring NEON when target has NEON",
			requirements:        []catalog.Requirement{neon},
			target:              &target.Target{CPU: neonProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when NEON is missing",
			requirements:        []catalog.Requirement{neon},
			target:              &target.Target{CPU: sveProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project unsupported when remoteproc is required but absent",
			requirements:        []catalog.Requirement{remoteproc},
			target:              &target.Target{},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project supported when remoteproc is required and present",
			requirements:        []catalog.Requirement{remoteproc},
			target:              &target.Target{Remoteproc: remoteProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported},
		},
		{
			name:                "supports project when every requirement is fulfilled",
			requirements:        []catalog.Requirement{sve, remoteproc},
			target:              &target.Target{CPU: sveProcessors, Remoteproc: remoteProcessors},
			compatibility:       catalog.CompatibilitySupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported, catalog.CompatibilitySupported},
		},
		{
			name:                "marks project unsupported when only some requirements are fulfilled",
			requirements:        []catalog.Requirement{sve, remoteproc},
			target:              &target.Target{CPU: sveProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilitySupported, catalog.CompatibilityUnsupported},
		},
		{
			name:                "marks project unsupported when none of required features are present",
			requirements:        []catalog.Requirement{sve, remoteproc},
			target:              &target.Target{CPU: neonProcessors},
			compatibility:       catalog.CompatibilityUnsupported,
			requirementStatuses: []catalog.CompatibilityStatus{catalog.CompatibilityUnsupported, catalog.CompatibilityUnsupported},
		},
		{
			name:          "supports project with no requirements and does not mutate input",
			target:        &target.Target{},
			compatibility: catalog.CompatibilitySupported,
		},
		{
			name:          "leaves compatibility unknown when evaluator is nil",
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

			got := catalog.AnnotateCompatibility(evaluatorForTarget(test.target), []catalog.Project{project})

			assert.Equal(t, want, got)
		})
	}
}

func evaluatorForTarget(value *target.Target) func(string) (any, error) {
	if value == nil {
		return nil
	}
	return func(name string) (any, error) {
		return map[string]any{
			"cpu": value.CPU, "memory": value.Memory, "remoteproc": value.Remoteproc,
		}[name], nil
	}
}
