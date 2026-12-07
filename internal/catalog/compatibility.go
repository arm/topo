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
	Compatibility       CompatibilityStatus            `json:"compatibility,omitempty"`
	CheckedRequirements []RequirementWithCompatibility `json:"-"`
}

type RequirementWithCompatibility struct {
	Requirement
	Compatibility CompatibilityStatus `json:"compatibility,omitempty"`
}

func annotateRequirements(reports map[string]fact.Report, requirements []Requirement) ([]RequirementWithCompatibility, error) {
	if len(requirements) == 0 {
		return nil, nil
	}
	checked := make([]RequirementWithCompatibility, len(requirements))
	for i, requirement := range requirements {
		checked[i].Requirement = requirement
		if reports == nil {
			continue
		}
		supported, err := evaluateFactExpression(requirement.Expression, reports)
		if err != nil {
			return nil, err
		}
		checked[i].Compatibility = CompatibilityUnsupported
		if supported {
			checked[i].Compatibility = CompatibilitySupported
		}
	}
	return checked, nil
}

func AnnotateCompatibility(reports map[string]fact.Report, projects []Project) ([]ProjectWithCompatibility, error) {
	if reports == nil {
		return withCompatibility(projects), nil
	}

	checked := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		checked[i].Project = project
		requirements, err := annotateRequirements(reports, project.Requirements)
		if err != nil {
			return nil, err
		}
		checked[i].CheckedRequirements = requirements
		checked[i].Compatibility = CompatibilitySupported
		for _, requirement := range requirements {
			if requirement.Compatibility == CompatibilityUnsupported {
				checked[i].Compatibility = CompatibilityUnsupported
				break
			}
		}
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
