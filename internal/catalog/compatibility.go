package catalog

import (
	"strings"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact"
)

type CompatibilityStatus string

const (
	CompatibilityUnknown     CompatibilityStatus = ""
	CompatibilitySupported   CompatibilityStatus = "supported"
	CompatibilityUnsupported CompatibilityStatus = "unsupported"
	CompatibilityError       CompatibilityStatus = "error"
)

type ProjectWithCompatibility struct {
	Project
	Compatibility       CompatibilityStatus            `json:"compatibility,omitempty"`
	CheckedRequirements []RequirementWithCompatibility `json:"checked_requirements,omitempty"`
	CheckedFeatures     []FeatureWithCompatibility     `json:"-"`
}

type RequirementWithCompatibility struct {
	Requirement
	Compatibility CompatibilityStatus `json:"compatibility,omitempty"`
	Error         string              `json:"error,omitempty"`
}

type FeatureWithCompatibility struct {
	Feature       string              `json:"feature"`
	Compatibility CompatibilityStatus `json:"compatibility,omitempty"`
}

func annotateRequirements(values map[string]map[string]any, requirements []Requirement) ([]RequirementWithCompatibility, CompatibilityStatus) {
	if len(requirements) == 0 {
		return nil, CompatibilitySupported
	}
	compatibility := CompatibilitySupported
	checked := make([]RequirementWithCompatibility, len(requirements))
	for i, requirement := range requirements {
		checked[i].Requirement = requirement
		if values == nil {
			compatibility = CompatibilityUnknown
			continue
		}
		supported, err := expression.EvaluateBoolean(requirement.Expression, values)
		if err != nil {
			compatibility = CompatibilityError
			checked[i].Compatibility = CompatibilityError
			checked[i].Error = err.Error()
			continue
		}
		checked[i].Compatibility = CompatibilityUnsupported
		if supported {
			checked[i].Compatibility = CompatibilitySupported
		} else if compatibility != CompatibilityError {
			compatibility = CompatibilityUnsupported
		}
	}
	return checked, compatibility
}

func annotateFeatures(reports map[string]fact.Report, features []string) []FeatureWithCompatibility {
	if len(features) == 0 {
		return nil
	}
	checked := make([]FeatureWithCompatibility, len(features))
	for i, feature := range features {
		checked[i].Feature = feature
		if reports == nil {
			continue
		}
		if isFeatureSupported(feature, reports) {
			checked[i].Compatibility = CompatibilitySupported
		} else {
			checked[i].Compatibility = CompatibilityUnsupported
		}
	}
	return checked
}

func isFeatureSupported(feature string, reports map[string]fact.Report) bool {
	normalized := strings.ToLower(strings.TrimSpace(feature))
	if normalized == "remoteproc" || normalized == "remoteproc-runtime" {
		return len(fact.RemoteprocNames(reports["target.remoteproc"])) > 0
	}
	flag := map[string]string{"neon": "asimd", "sve": "sve", "sve2": "sve2", "sme": "sme", "sme2": "sme2"}[normalized]
	for key, entry := range reports["target.cpu"] {
		if flag != "" && strings.HasSuffix(key, ".features."+flag) && entry.Value.EqualBool(true) {
			return true
		}
	}
	return false
}

func AnnotateCompatibility(reports map[string]fact.Report, projects []Project) ([]ProjectWithCompatibility, error) {
	return annotateCompatibility(reports, projects, true)
}

func AnnotateFeatureCompatibility(reports map[string]fact.Report, projects []Project) ([]ProjectWithCompatibility, error) {
	return annotateCompatibility(reports, projects, false)
}

func annotateCompatibility(reports map[string]fact.Report, projects []Project, evaluateRequirements bool) ([]ProjectWithCompatibility, error) {
	if reports == nil {
		return withCompatibility(projects), nil
	}

	var values map[string]map[string]any
	if evaluateRequirements {
		values = fact.ReportsToValues(reports)
	}
	checked := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		checked[i].Project = project
		checked[i].Compatibility = CompatibilitySupported
		if len(project.Features) > 0 {
			checked[i].CheckedFeatures = annotateFeatures(reports, project.Features)
			checked[i].Compatibility = CompatibilityUnsupported
			for _, feature := range checked[i].CheckedFeatures {
				if feature.Compatibility == CompatibilitySupported {
					checked[i].Compatibility = CompatibilitySupported
					break
				}
			}
		}
		if evaluateRequirements && len(project.Requirements) > 0 {
			checked[i].CheckedRequirements, checked[i].Compatibility = annotateRequirements(values, project.Requirements)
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
