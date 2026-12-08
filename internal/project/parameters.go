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

func LoadParameters(scope Scope) ([]parameter.Parameter, error) {
	composeFiles := scope.ComposeFiles
	var parameters []parameter.Parameter
	parameterIndexes := make(map[string]int)
	for _, composeFile := range composeFiles {
		declared, err := loadParameterMetadata(composeFile)
		if err != nil {
			return nil, err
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
	if len(parameters) == 0 {
		return parameters, nil
	}

	environmentFiles := scope.EnvFiles
	currentValues, err := env.CurrentValues(environmentFiles)
	if err != nil {
		return nil, fmt.Errorf("failed to load current environment values: %w", err)
	}

	parsedComposeConfig, err := readUninterpolated(composeFiles)
	if err != nil {
		return nil, err
	}
	references := collectParameterReferences(parsedComposeConfig)
	for i := range parameters {
		param := &parameters[i]
		param.References = references[param.Name]
		if value, present := currentValues[param.Name]; present {
			param.ExistingValue = &value
		}
	}
	return parameters, nil
}

func loadParameterMetadata(composeFilePath string) ([]parameter.Parameter, error) {
	reader, err := os.Open(composeFilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open compose file: %w", err)
	}
	defer reader.Close() //nolint:errcheck

	var raw parameterFile
	decoder := yaml.NewDecoder(reader)
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("failed to decode project metadata: %w", err)
	}

	if len(raw.Metadata.Parameters) == 0 && len(raw.Metadata.Args) > 0 {
		logger.Warn("x-topo.args is deprecated; use x-topo.parameters instead")
		raw.Metadata.Parameters = raw.Metadata.Args
	}

	parameters := make([]parameter.Parameter, 0, len(raw.Metadata.Parameters))
	for name, param := range raw.Metadata.Parameters {
		p := parameter.Parameter{Name: name, Description: param.Description, Example: param.Example}
		if param.Source.Kind != 0 {
			if err := param.Source.Decode(&p.Source); err != nil {
				return nil, fmt.Errorf("invalid source for parameter %q in %s: %w", name, composeFilePath, err)
			}
		}
		picker := &param.BrowserPicker
		if picker.Kind == yaml.AliasNode {
			picker = picker.Alias
		}
		if picker.Kind != 0 {
			if picker.Kind != yaml.ScalarNode || picker.ShortTag() != "!!str" {
				return nil, fmt.Errorf("invalid browser_picker for parameter %q in %s: expected a string", name, composeFilePath)
			}
			p.BrowserPicker = new(picker.Value)
		}
		parameters = append(parameters, p)
	}

	return parameters, nil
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
	Parameters map[string]parameterFields `yaml:"parameters,omitempty"`
	Args       map[string]parameterFields `yaml:"args,omitempty"`
}

type parameterFields struct {
	Source        yaml.Node `yaml:"source,omitempty"`
	BrowserPicker yaml.Node `yaml:"browser_picker,omitempty"`
	Description   string    `yaml:"description"`
	Example       string    `yaml:"example,omitempty"`
}
