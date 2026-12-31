package views

import (
	"strings"
	"text/template"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/output/style"
	"github.com/arm/topo/internal/output/term"
)

func getFuncMap(renderer term.Renderer) template.FuncMap {
	f := template.FuncMap{
		"join":         strings.Join,
		"projectTitle": func(s string) string { return renderer.Style(style.Emphasis, s) },
		"label":        func(s string) string { return renderer.Style(style.Secondary, s) },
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

func compatibilityMark(c catalog.CompatibilityStatus, renderer term.Renderer) string {
	if c == catalog.CompatibilityStatusError {
		return renderer.Style(style.Secondary, "?")
	}
	if c == catalog.CompatibilityStatusCompatible {
		return renderer.Style(style.Success, "✓")
	}
	if c == catalog.CompatibilityStatusIncompatible {
		return renderer.Style(style.Failure, "✗")
	}
	return ""
}

func cloneSource(project catalog.ProjectWithCompatibility) string {
	if project.Ref != "" {
		return project.URL + "#" + project.Ref
	}
	return project.URL
}
