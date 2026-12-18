package project

import (
	"cmp"
	"fmt"
	"os"
	"slices"

	"github.com/arm/topo/internal/env"
	"github.com/arm/topo/internal/output/logger"
	"github.com/arm/topo/internal/parameter"
	"github.com/compose-spec/compose-go/v2/template"
	"gopkg.in/yaml.v3"
)

func LoadParameters(scope Scope) (parameter.ProjectParameters, error) {
	composeFiles := scope.ComposeFiles
	var parameters []parameter.Parameter
	var firstProjectName *string
	parameterIndexes := make(map[string]int)
	for _, composeFile := range composeFiles {
		declared, name, err := loadParameterMetadata(composeFile)
		if err != nil {
			return parameter.ProjectParameters{}, err
		}
		if firstProjectName == nil {
			firstProjectName = name
		}
		for _, declaration := range declared {
			if index, exists := parameterIndexes[declaration.Name]; exists {
				parameters[index] = declaration
				continue
			}
			parameterIndexes[declaration.Name] = len(parameters)
			parameters = append(parameters, declaration)
		}
	}
	projectParameters := parameter.ProjectParameters{Parameters: parameters}
	if firstProjectName != nil {
		projectParameters.ProjectName = *firstProjectName
	}
	if len(parameters) == 0 {
		return projectParameters, nil
	}

	environmentFiles := scope.EnvFiles
	currentValues, err := env.CurrentValues(environmentFiles)
	if err != nil {
		return parameter.ProjectParameters{}, fmt.Errorf("failed to load current environment values: %w", err)
	}

	parsedComposeConfig, err := readUninterpolated(composeFiles)
	if err != nil {
		return parameter.ProjectParameters{}, err
	}
	references := collectParameterReferences(parsedComposeConfig)
	for i := range parameters {
		param := &parameters[i]
		param.References = references[param.Name]
		if value, present := currentValues[param.Name]; present {
			param.ExistingValue = &value
		}
	}
	return projectParameters, nil
}

func loadParameterMetadata(composeFilePath string) ([]parameter.Parameter, *string, error) {
	reader, err := os.Open(composeFilePath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open compose file: %w", err)
	}
	defer reader.Close() //nolint:errcheck

	var raw parameterFile
	decoder := yaml.NewDecoder(reader)
	if err := decoder.Decode(&raw); err != nil {
		return nil, nil, fmt.Errorf("failed to decode project metadata: %w", err)
	}

	if len(raw.Metadata.Parameters) == 0 && len(raw.Metadata.Args) > 0 {
		logger.Warn("x-topo.args is deprecated; use x-topo.parameters instead")
		raw.Metadata.Parameters = raw.Metadata.Args
	}

	parameters := make([]parameter.Parameter, 0, len(raw.Metadata.Parameters))
	for _, fields := range raw.Metadata.Parameters {
		name := fields.Name
		param := parameter.Parameter{Name: name, Description: fields.Description, Example: fields.Example}
		if fields.Source.Kind != 0 {
			if err := fields.Source.Decode(&param.Source); err != nil {
				return nil, nil, fmt.Errorf("invalid source for parameter %q in %s: %w", name, composeFilePath, err)
			}
		}
		if fields.BrowserPicker.Kind != 0 {
			if err := fields.BrowserPicker.Decode(&param.BrowserPicker); err != nil {
				return nil, nil, fmt.Errorf("invalid browser_picker for parameter %q in %s: %w", name, composeFilePath, err)
			}
		}
		parameters = append(parameters, param)
	}

	return parameters, raw.Metadata.Name, nil
}

func collectParameterReferences(model map[string]any) map[string][]parameter.Reference {
	type node struct {
		path  string
		value any
	}
	references := map[string][]parameter.Reference{}
	pending := []node{{value: model}}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		switch value := current.value.(type) {
		case map[string]any:
			for key, child := range value {
				path := key
				if current.path != "" {
					path = current.path + "." + key
				}
				pending = append(pending, node{path: path, value: child})
			}
		case []any:
			for index, child := range value {
				path := fmt.Sprintf("%s[%d]", current.path, index)
				pending = append(pending, node{path: path, value: child})
			}
		case string:
			for name := range template.ExtractVariables(map[string]any{"reference": value}, nil) {
				references[name] = append(references[name], parameter.Reference{
					Path:       current.path,
					Expression: value,
				})
			}
		}
	}
	for _, usages := range references {
		slices.SortFunc(usages, func(a, b parameter.Reference) int {
			return cmp.Compare(a.Path, b.Path)
		})
	}
	return references
}

type parameterFile struct {
	Metadata parameterMetadata `yaml:"x-topo"`
}

type parameterMetadata struct {
	Name       *string               `yaml:"name"`
	Parameters parameterDeclarations `yaml:"parameters,omitempty"`
	Args       parameterDeclarations `yaml:"args,omitempty"`
}

type parameterDeclarations []parameterFields

func (declarations *parameterDeclarations) UnmarshalYAML(node *yaml.Node) error {
	var entries map[string]yaml.Node
	if err := node.Decode(&entries); err != nil {
		return err
	}

	// Decode as a map to retain YAML merge precedence, then recover source order.
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		left, right := entries[a], entries[b]
		if order := cmp.Compare(left.Line, right.Line); order != 0 {
			return order
		}
		return cmp.Compare(left.Column, right.Column)
	})

	ordered := make(parameterDeclarations, 0, len(entries))
	for _, name := range names {
		entry := entries[name]
		fields := parameterFields{Name: name}
		if err := entry.Decode(&fields); err != nil {
			return err
		}
		ordered = append(ordered, fields)
	}
	*declarations = ordered
	return nil
}

type parameterFields struct {
	Name          string    `yaml:"-"`
	Source        yaml.Node `yaml:"source,omitempty"`
	BrowserPicker yaml.Node `yaml:"browser_picker,omitempty"`
	Description   string    `yaml:"description"`
	Example       string    `yaml:"example,omitempty"`
}
