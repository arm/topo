package catalog

import "github.com/arm/topo/internal/probe"

type CompatibilityStatus string

const (
	CompatibilityUnknown     CompatibilityStatus = ""
	CompatibilitySupported   CompatibilityStatus = "supported"
	CompatibilityUnsupported CompatibilityStatus = "unsupported"
)

type ProjectWithCompatibility struct {
	Project
	Compatibility CompatibilityStatus `json:"compatibility,omitempty"`
}

func AnnotateCompatibility(profile *probe.HardwareProfile, projects []Project) ([]ProjectWithCompatibility, error) {
	if profile == nil {
		return withCompatibility(projects), nil
	}

	hardwareProfile := *profile

	checked := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		checked[i].Project = project
		status, err := compatibilityStatus(hardwareProfile, project)
		if err != nil {
			return nil, err
		}
		checked[i].Compatibility = status
	}

	return checked, nil
}

func withCompatibility(projects []Project) []ProjectWithCompatibility {
	withCompatibility := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		withCompatibility[i] = ProjectWithCompatibility{Project: project}
	}
	return withCompatibility
}

func compatibilityStatus(profile probe.HardwareProfile, project Project) (CompatibilityStatus, error) {
	supported, err := isProjectSupported(profile, project)
	if err != nil {
		return CompatibilityUnknown, err
	}
	if supported {
		return CompatibilitySupported, nil
	}
	return CompatibilityUnsupported, nil
}

func isProjectSupported(profile probe.HardwareProfile, project Project) (bool, error) {
	for _, req := range project.Requirements {
		supported, err := evaluateCompatibilityExpression(req.Expression, profile)
		if err != nil {
			return false, err
		}
		if !supported {
			return false, nil
		}
	}

	return true, nil
}
