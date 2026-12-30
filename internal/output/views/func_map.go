package views

import (
	"strings"
	"text/template"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/output/term"
)

func getFuncMap(palette term.Palette) template.FuncMap {
	f := template.FuncMap{
		"join":  strings.Join,
		"bold":  func(s string) string { return palette.Color(term.Bold, s) },
		"label": func(s string) string { return palette.Color(term.Gray, s) },
	}

	return f
}

func formatProjectDescription(description string) string {
	paragraphs := strings.Split(strings.TrimSpace(description), "\n\n")
	for i, paragraph := range paragraphs {
		if !strings.Contains(paragraph, "\n- ") && !strings.Contains(paragraph, "\n* ") {
			paragraphs[i] = strings.ReplaceAll(paragraph, "\n", " ")
		}
	}
	return term.WrapText(strings.Join(paragraphs, "\n\n"), projectWidth, 0)
}

func compatibilityMark(c catalog.CompatibilityStatus, palette term.Palette) string {
	if c == catalog.CompatibilityStatusError {
		return palette.Color(term.Gray, "?")
	}
	if c == catalog.CompatibilityStatusCompatible {
		return palette.Color(term.Green, "✓")
	}
	if c == catalog.CompatibilityStatusIncompatible {
		return palette.Color(term.Red, "✗")
	}
	return ""
}

func cloneSource(project catalog.ProjectWithCompatibility) string {
	if project.Ref != "" {
		return project.URL + "#" + project.Ref
	}
	return project.URL
}
