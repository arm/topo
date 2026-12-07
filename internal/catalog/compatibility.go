package catalog

import "github.com/arm/topo/internal/fact"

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

func AnnotateCompatibility(reports map[string]fact.Report, projects []Project) ([]ProjectWithCompatibility, error) {
	if reports == nil {
		return withCompatibility(projects), nil
	}

	checked := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		checked[i].Project = project
		status, err := compatibilityStatus(reports, project)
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

func compatibilityStatus(reports map[string]fact.Report, project Project) (CompatibilityStatus, error) {
	supported, err := isProjectSupported(reports, project)
	if err != nil {
		return CompatibilityUnknown, err
	}
	if supported {
		return CompatibilitySupported, nil
	}
	return CompatibilityUnsupported, nil
}

func isProjectSupported(reports map[string]fact.Report, project Project) (bool, error) {
	for _, req := range project.Requirements {
		supported, err := evaluateFactExpression(req.Expression, reports)
		if err != nil {
			return false, err
		}
		if !supported {
			return false, nil
		}
	}

	return true, nil
}
