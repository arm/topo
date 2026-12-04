package catalog_test

import (
	"testing"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/probe"
	"github.com/stretchr/testify/assert"
)

func TestAnnotateCompatibilityErrors(t *testing.T) {
	for _, test := range []struct {
		name       string
		expression string
		message    string
	}{
		{"rejects malformed CEL", "profile.", "compile requirement"},
		{"rejects non-boolean results", "profile.TotalMemoryKb", "must return a boolean"},
		{"returns runtime errors", `profile.HostProcessors[0].Features.size() > 0`, "evaluate requirement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := catalog.Project{Requirements: []catalog.Requirement{{Expression: test.expression}}}
			profile := probe.HardwareProfile{}

			got, err := catalog.AnnotateCompatibility(&profile, []catalog.Project{project})

			assert.ErrorContains(t, err, test.message)
			assert.Nil(t, got)
		})
	}
}

func TestAnnotateCompatibility(t *testing.T) {
	t.Run("supports project requiring SVE when target has SVE", func(t *testing.T) {
		project := catalog.Project{
			Name: "sve-project",
			Requirements: []catalog.Requirement{
				{Description: "SVE is enabled", Expression: `profile.HostProcessors.exists(p, "sve" in p.Features)`},
			},
		}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{
			HostProcessors: []probe.HostProcessor{
				{Features: []string{"asimd", "sve"}},
			},
		}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilitySupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when SVE is missing", func(t *testing.T) {
		project := catalog.Project{Name: "sve-project", Requirements: []catalog.Requirement{{Expression: `profile.HostProcessors.exists(p, "sve" in p.Features)`}}}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{
			HostProcessors: []probe.HostProcessor{
				{Features: []string{"asimd"}},
			},
		}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilityUnsupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("supports project requiring NEON when target has NEON", func(t *testing.T) {
		project := catalog.Project{Name: "neon-project", Requirements: []catalog.Requirement{{Expression: `profile.HostProcessors.exists(p, "asimd" in p.Features)`}}}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{
			HostProcessors: []probe.HostProcessor{
				{Features: []string{"asimd"}},
			},
		}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilitySupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when NEON is missing", func(t *testing.T) {
		project := catalog.Project{Name: "neon-project", Requirements: []catalog.Requirement{{Expression: `profile.HostProcessors.exists(p, "asimd" in p.Features)`}}}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{
			HostProcessors: []probe.HostProcessor{
				{Features: []string{"sve"}},
			},
		}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilityUnsupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when remoteproc is required but absent", func(t *testing.T) {
		project := catalog.Project{Name: "rp-project", Requirements: []catalog.Requirement{{Expression: `size(profile.RemoteProcessors) > 0`}}}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilityUnsupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project supported when remoteproc is required and present", func(t *testing.T) {
		project := catalog.Project{Name: "rp-project", Requirements: []catalog.Requirement{{Expression: `size(profile.RemoteProcessors) > 0`}}}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{
			RemoteProcessors: []probe.RemoteProcessor{
				{Name: "m3"},
			},
		}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilitySupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("supports project when every requirement is fulfilled", func(t *testing.T) {
		project := catalog.Project{Name: "multi-feature-project", Requirements: []catalog.Requirement{
			{Expression: `profile.HostProcessors.exists(p, "sve" in p.Features)`},
			{Expression: `size(profile.RemoteProcessors) > 0`},
		}}
		profile := probe.HardwareProfile{
			HostProcessors:   []probe.HostProcessor{{Features: []string{"sve"}}},
			RemoteProcessors: []probe.RemoteProcessor{{Name: "m3"}},
		}
		want := []catalog.ProjectWithCompatibility{{Project: project, Compatibility: catalog.CompatibilitySupported}}

		got, err := catalog.AnnotateCompatibility(&profile, []catalog.Project{project})

		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when only some requirements are fulfilled", func(t *testing.T) {
		project := catalog.Project{Name: "multi-feature-project", Requirements: []catalog.Requirement{{Expression: `profile.HostProcessors.exists(p, "sve" in p.Features)`}, {Expression: `size(profile.RemoteProcessors) > 0`}}}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{
			HostProcessors: []probe.HostProcessor{
				{Features: []string{"asimd", "sve"}},
			},
		}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilityUnsupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("marks project unsupported when none of required features are present", func(t *testing.T) {
		project := catalog.Project{Name: "multi-feature-project", Requirements: []catalog.Requirement{{Expression: `profile.HostProcessors.exists(p, "sve" in p.Features)`}, {Expression: `size(profile.RemoteProcessors) > 0`}}}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{
			HostProcessors: []probe.HostProcessor{
				{Features: []string{"asimd"}},
			},
		}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilityUnsupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("supports project with no requirements and does not mutate input", func(t *testing.T) {
		project := catalog.Project{Name: "plain"}
		projects := []catalog.Project{project}
		profile := probe.HardwareProfile{}

		got, err := catalog.AnnotateCompatibility(&profile, projects)
		want := []catalog.ProjectWithCompatibility{
			{Project: project, Compatibility: catalog.CompatibilitySupported},
		}
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("leaves compatibility unknown when profile is nil", func(t *testing.T) {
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
