package project

import (
	"path/filepath"

	"github.com/arm/topo/internal/env"
)

type Scope struct {
	ComposeFiles []string
	Env          []string
	EnvFiles     []string
}

func BuildScope(composeFiles []string, target string, envFiles []string) (Scope, error) {
	targetEnv := []string{}
	if target != "" {
		var err error
		targetEnv, err = env.ResolveTargetEnv(target)
		if err != nil {
			return Scope{}, err
		}
	}

	scope := Scope{ComposeFiles: composeFiles, Env: targetEnv, EnvFiles: envFiles}
	return scope, nil
}

func (scope Scope) CollectEnvironmentFiles() ([]string, error) {
	if len(scope.EnvFiles) > 0 {
		return scope.EnvFiles, nil
	}
	return collectEnvFiles(scope.ComposeFiles)
}

func collectEnvFiles(composeFiles []string) ([]string, error) {
	var environmentFiles []string
	for _, composeFile := range composeFiles {
		paths, err := env.ResolveFiles(filepath.Dir(composeFile), env.DefaultFilenames, true)
		if err != nil {
			return nil, err
		}
		environmentFiles = append(environmentFiles, paths...)
	}
	return environmentFiles, nil
}
