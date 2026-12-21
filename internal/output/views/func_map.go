package views

import (
	"strings"
	"text/template"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/output/term"
)

func getFuncMap(palette term.Palette) template.FuncMap {
	f := template.FuncMap{
		"join":              strings.Join,
		"wrap":              wrapProjectDescription,
		"bold":              func(s string) string { return palette.Color(term.Bold, s) },
		"label":             func(s string) string { return palette.Color(term.Gray, s) },
		"divider":           func() string { return palette.Color(term.Dim, strings.Repeat("─", projectWidth)) },
		"indentError":       func(s string) string { return "       " + strings.ReplaceAll(s, "\n", "\n       ") },
		"white":             func(s string) string { return palette.Color(term.White, s) },
		"compatibilityMark": func(c catalog.CompatibilityStatus) string { return compatibilityMark(c, palette) },
		"cloneSource":       func(project catalog.ProjectWithCompatibility) string { return cloneSource(project, palette) },
	}

	return f
}

func compatibilityMark(c catalog.CompatibilityStatus, palette term.Palette) string {
	if c == catalog.CompatibilityError {
		return palette.Color(term.Gray, "?")
	}
	if c == catalog.CompatibilitySupported {
		return palette.Color(term.Green, "✓")
	}
	if c == catalog.CompatibilityUnsupported {
		return palette.Color(term.Red, "✗")
	}
	return ""
}

func cloneSource(project catalog.ProjectWithCompatibility, palette term.Palette) string {
	source := palette.Link(project.URL, project.URL)
	if project.Ref != "" {
		source += palette.Color(term.Dim, "#"+project.Ref)
	}
	return source
}
