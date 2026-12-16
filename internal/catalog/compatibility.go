package catalog

import (
	"fmt"
	"strings"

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

func annotateRequirements(evaluate func(string) (bool, error), requirements []Requirement) ([]RequirementWithCompatibility, CompatibilityStatus) {
	compatibility := CompatibilitySupported
	checked := make([]RequirementWithCompatibility, len(requirements))
	for i, requirement := range requirements {
		checked[i].Requirement = requirement
		if evaluate == nil {
			compatibility = CompatibilityUnknown
			continue
		}
		supported, err := evaluateRequirement(requirement.Expression, evaluate)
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

func evaluateRequirement(source string, evaluate func(string) (bool, error)) (bool, error) {
	source = strings.TrimSpace(source)
	if !strings.HasPrefix(source, "{{") || !strings.HasSuffix(source, "}}") {
		return false, fmt.Errorf("requirement expression %q must be wrapped in {{ ... }}", source)
	}
	return evaluate(strings.TrimSpace(source[2 : len(source)-2]))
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

func supportedFeatures(targetFacts fact.TargetReport) map[string]bool {
	supported := make(map[string]bool)
	features := map[string]string{"asimd": "neon", "sve": "sve", "sve2": "sve2", "sme": "sme", "sme2": "sme2"}
	for _, processor := range targetFacts.CPU {
		for _, flag := range processor.Features {
			if feature, known := features[flag]; known {
				supported[feature] = true
			}
		}
	}
	if len(targetFacts.Remoteproc) > 0 {
		supported["remoteproc"] = true
		supported["remoteproc-runtime"] = true
	}
	return supported
}

func AnnotateRequirementsCompatibility(targetFacts *fact.TargetReport, projects []Project) []ProjectWithCompatibility {
	if targetFacts == nil {
		return withCompatibility(projects)
	}

	evaluate := fact.NewReportBooleanEvaluator(targetFacts)
	checked := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		checked[i].Project = project
		checked[i].Compatibility = CompatibilitySupported
		if len(project.Requirements) > 0 {
			checked[i].CheckedRequirements, checked[i].Compatibility = annotateRequirements(evaluate, project.Requirements)
		}
	}
	return checked
}

func AnnotateFeatureCompatibility(targetFacts *fact.TargetReport, projects []Project) []ProjectWithCompatibility {
	if targetFacts == nil {
		return withCompatibility(projects)
	}

	supported := supportedFeatures(*targetFacts)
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
