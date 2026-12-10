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
	var declarations []parameterDeclaration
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
				declarations[index] = declaration
				continue
			}
			parameterIndexes[declaration.Name] = len(declarations)
			declarations = append(declarations, declaration)
		}
	}
	input := parameter.ProjectParameters{}
	if firstProjectName != nil {
		input.ProjectName = *firstProjectName
	}
	if len(declarations) == 0 {
		return input, nil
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
	input.Parameters = make([]parameter.Parameter, 0, len(declarations))
	for _, declaration := range declarations {
		param := parameter.Parameter{
			Name:          declaration.Name,
			Description:   declaration.Description,
			Example:       declaration.Example,
			Source:        declaration.Source,
			BrowserPicker: declaration.BrowserPicker,
			References:    references[declaration.Name],
		}
		if value, present := currentValues[param.Name]; present {
			param.ExistingValue = &value
		}
		input.Parameters = append(input.Parameters, param)
	}
	return input, nil
}

func loadParameterMetadata(composeFilePath string) ([]parameterDeclaration, *string, error) {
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

	declarations := make([]parameterDeclaration, 0, len(raw.Metadata.Parameters))
	for name, param := range raw.Metadata.Parameters {
		declaration := parameterDeclaration{Name: name, Description: param.Description, Example: param.Example}
		if param.Source.Kind != 0 {
			if err := param.Source.Decode(&declaration.Source); err != nil {
				return nil, nil, fmt.Errorf("invalid source for parameter %q in %s: %w", name, composeFilePath, err)
			}
		}
		if param.BrowserPicker.Kind != 0 {
			if err := param.BrowserPicker.Decode(&declaration.BrowserPicker); err != nil {
				return nil, nil, fmt.Errorf("invalid browser_picker for parameter %q in %s: %w", name, composeFilePath, err)
			}
		}
		declarations = append(declarations, declaration)
	}

	return declarations, raw.Metadata.Name, nil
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

type parameterDeclaration struct {
	Name          string
	Description   string
	Example       string
	Source        *string
	BrowserPicker *string
}

type parameterFile struct {
	Metadata parameterMetadata `yaml:"x-topo"`
}

type parameterMetadata struct {
	Name       *string                    `yaml:"name"`
	Parameters map[string]parameterFields `yaml:"parameters,omitempty"`
	Args       map[string]parameterFields `yaml:"args,omitempty"`
}

type parameterFields struct {
	Source        yaml.Node `yaml:"source,omitempty"`
	BrowserPicker yaml.Node `yaml:"browser_picker,omitempty"`
	Description   string    `yaml:"description"`
	Example       string    `yaml:"example,omitempty"`
}
