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

func annotateRequirements(values map[string]any, requirements []Requirement) ([]RequirementWithCompatibility, CompatibilityStatus) {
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

func annotateFeatures(supported map[string]bool, features []string) []FeatureWithCompatibility {
	if len(features) == 0 {
		return nil
	}
	checked := make([]FeatureWithCompatibility, len(features))
	for i, feature := range features {
		checked[i].Feature = feature
		if supported == nil {
			continue
		}
		if supported[strings.ToLower(strings.TrimSpace(feature))] {
			checked[i].Compatibility = CompatibilitySupported
		} else {
			checked[i].Compatibility = CompatibilityUnsupported
		}
	}
	return checked
}

func supportedFeatures(target *fact.TargetReport) map[string]bool {
	supported := make(map[string]bool)
	features := map[string]string{"asimd": "neon", "sve": "sve", "sve2": "sve2", "sme": "sme", "sme2": "sme2"}
	for _, processor := range target.CPU {
		for _, flag := range processor.Features {
			if feature, known := features[flag]; known {
				supported[feature] = true
			}
		}
	}
	if len(target.Remoteproc) > 0 {
		supported["remoteproc"] = true
		supported["remoteproc-runtime"] = true
	}
	return supported
}

func AnnotateCompatibility(target *fact.TargetReport, projects []Project) []ProjectWithCompatibility {
	return annotateCompatibility(target, projects, true)
}

func AnnotateFeatureCompatibility(target *fact.TargetReport, projects []Project) []ProjectWithCompatibility {
	return annotateCompatibility(target, projects, false)
}

func annotateCompatibility(target *fact.TargetReport, projects []Project, evaluateRequirements bool) []ProjectWithCompatibility {
	if target == nil {
		return withCompatibility(projects)
	}

	supported := supportedFeatures(target)
	values := map[string]any{
		"cpu": target.CPU, "memory": target.Memory, "remoteproc": target.Remoteproc,
	}
	checked := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		checked[i].Project = project
		checked[i].Compatibility = CompatibilitySupported
		if len(project.Features) > 0 {
			checked[i].CheckedFeatures = annotateFeatures(supported, project.Features)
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

	return checked
}

func withCompatibility(projects []Project) []ProjectWithCompatibility {
	withCompatibility := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		withCompatibility[i] = ProjectWithCompatibility{Project: project}
	}
	return withCompatibility
}
