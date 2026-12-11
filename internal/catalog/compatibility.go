package catalog

import (
	"strings"

	"cel.dev/cel-go/interpreter"
	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/target"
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

func annotateRequirements(activation interpreter.Activation, requirements []Requirement) ([]RequirementWithCompatibility, CompatibilityStatus) {
	compatibility := CompatibilitySupported
	checked := make([]RequirementWithCompatibility, len(requirements))
	for i, requirement := range requirements {
		checked[i].Requirement = requirement
		if activation == nil {
			compatibility = CompatibilityUnknown
			continue
		}
		supported, err := expression.EvaluateBoolean(requirement.Expression, activation)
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

func supportedFeatures(evaluate func(string) (any, error)) map[string]bool {
	processors, err := evaluate("cpu")
	if err != nil {
		return nil
	}
	remoteProcessors, err := evaluate("remoteproc")
	if err != nil {
		return nil
	}
	supported := make(map[string]bool)
	features := map[string]string{"asimd": "neon", "sve": "sve", "sve2": "sve2", "sme": "sme", "sme2": "sme2"}
	for _, processor := range processors.([]target.CPU) {
		for _, flag := range processor.Features {
			if feature, known := features[flag]; known {
				supported[feature] = true
			}
		}
	}
	if len(remoteProcessors.([]target.RemoteProcessor)) > 0 {
		supported["remoteproc"] = true
		supported["remoteproc-runtime"] = true
	}
	return supported
}

func AnnotateCompatibility(evaluate func(string) (any, error), projects []Project) []ProjectWithCompatibility {
	return annotateCompatibility(evaluate, projects, true)
}

func AnnotateFeatureCompatibility(evaluate func(string) (any, error), projects []Project) []ProjectWithCompatibility {
	return annotateCompatibility(evaluate, projects, false)
}

func annotateCompatibility(evaluate func(string) (any, error), projects []Project, evaluateRequirements bool) []ProjectWithCompatibility {
	if evaluate == nil {
		return withCompatibility(projects)
	}

	supported := supportedFeatures(evaluate)
	environment, err := expression.Environment()
	if err != nil {
		panic(err) // The environment uses only static types and options.
	}
	activation := target.NewCELActivation(evaluate, environment.CELTypeAdapter())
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
			if supported == nil {
				checked[i].Compatibility = CompatibilityUnknown
			}
		}
		if evaluateRequirements && len(project.Requirements) > 0 {
			checked[i].CheckedRequirements, checked[i].Compatibility = annotateRequirements(activation, project.Requirements)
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
