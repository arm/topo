package project

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/arm/topo/internal/compose"
	"github.com/arm/topo/internal/env"
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/parameter"
)

func Clone(output io.Writer, path string, src Source, resolver parameter.Resolver) error {
	progress := term.NewProgress(output)
	if err := progress.Header("Copy files"); err != nil {
		return err
	}
	if err := copyProject(src, path); err != nil {
		return err
	}

	composeFilePath, err := compose.FindDefaultFile(path)
	if err != nil {
		return err
	}

	if err := progress.Header("Configure project"); err != nil {
		return err
	}
	if err := configureProject(composeFilePath, resolver); err != nil {
		if rmErr := os.RemoveAll(path); rmErr != nil {
			return errors.Join(err, rmErr)
		}
		return fmt.Errorf("configure failed: %w", err)
	}

	if err := progress.Header("Project ready"); err != nil {
		return err
	}
	return printSummary(output, path)
}

func configureProject(composeFilePath string, resolver parameter.Resolver) error {
	envFiles, err := env.ResolveFiles(filepath.Dir(composeFilePath), env.DefaultFilenames, true)
	if err != nil {
		return err
	}

	scope, err := BuildScope([]string{composeFilePath}, "", envFiles)
	if err != nil {
		return err
	}

	changes, err := Configure(scope, resolver)
	if err != nil || changes == nil {
		return err
	}

	outputPath := filepath.Join(filepath.Dir(composeFilePath), env.DefaultFilename)
	return env.UpdateFile(outputPath, changes)
}

func copyProject(src Source, path string) error {
	if err := src.CopyTo(path); err != nil {
		if errDestDirExists, ok := errors.AsType[DestDirExistsError](err); ok {
			return fmt.Errorf("%w: please choose a different project directory or remove the existing directory", errDestDirExists)
		}
		return fmt.Errorf("failed to copy project: %w", err)
	}
	return nil
}

func printSummary(output io.Writer, path string) error {
	toPrint := fmt.Sprintf(`Created in '%s'

Now run:
  cd %s
  topo deploy

A deployment target is required. Provide --target or set TOPO_TARGET.`, path, path)

	_, err := fmt.Fprintln(output, toPrint)
	return err
}
