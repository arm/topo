package catalog

import (
	"fmt"
	"strings"

	"github.com/arm/topo/internal/fact"
)

type CompatibilityStatus string

const (
	CompatibilityUnknown CompatibilityStatus = ""
	Compatible           CompatibilityStatus = "compatible"
	Incompatible         CompatibilityStatus = "incompatible"
	CompatibilityError   CompatibilityStatus = "error"
)

type ProjectWithCompatibility struct {
	Project
	Compatibility       CompatibilityStatus            `json:"compatibility,omitempty"`
	CheckedRequirements []RequirementWithCompatibility `json:"checked_requirements,omitempty"`
}

type RequirementWithCompatibility struct {
	Requirement
	Compatibility CompatibilityStatus `json:"compatibility,omitempty"`
	Error         string              `json:"error,omitempty"`
}

func annotateRequirements(evaluate func(string) (bool, error), requirements []Requirement) ([]RequirementWithCompatibility, CompatibilityStatus) {
	compatibility := Compatible
	checked := make([]RequirementWithCompatibility, len(requirements))
	for i, requirement := range requirements {
		checked[i].Requirement = requirement
		met, err := evaluateRequirement(requirement.Condition, evaluate)
		if err != nil {
			compatibility = CompatibilityError
			checked[i].Compatibility = CompatibilityError
			checked[i].Error = err.Error()
			continue
		}
		checked[i].Compatibility = Incompatible
		if met {
			checked[i].Compatibility = Compatible
		} else if compatibility != CompatibilityError {
			compatibility = Incompatible
		}
	}
	return checked, compatibility
}

func evaluateRequirement(source string, evaluate func(string) (bool, error)) (bool, error) {
	source = strings.TrimSpace(source)
	if !strings.HasPrefix(source, "{{") || !strings.HasSuffix(source, "}}") {
		return false, fmt.Errorf("requirement condition %q must be wrapped in {{ ... }}", source)
	}
	return evaluate(strings.TrimSpace(source[2 : len(source)-2]))
}

func AnnotateRequirementsCompatibility(targetFacts *fact.TargetReport, projects []Project) []ProjectWithCompatibility {
	if targetFacts == nil {
		return withCompatibility(projects)
	}

	evaluate := fact.NewReportBooleanEvaluator(targetFacts)
	checked := make([]ProjectWithCompatibility, len(projects))
	for i, project := range projects {
		checked[i].Project = project
		checked[i].Compatibility = Compatible
		if len(project.Requirements) > 0 {
			checked[i].CheckedRequirements, checked[i].Compatibility = annotateRequirements(evaluate, project.Requirements)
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
