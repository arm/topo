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
		"wrap":              func(s string) string { return term.WrapText(s, 80, 2) },
		"cyan":              func(s string) string { return palette.Color(term.Cyan, s) },
		"blue":              func(s string) string { return palette.Color(term.Blue, s) },
		"yellow":            func(s string) string { return palette.Color(term.Yellow, s) },
		"red":               func(s string) string { return palette.Color(term.Red, s) },
		"compatibilityMark": func(c catalog.CompatibilityStatus) string { return compatibilityMark(c, palette) },
		"cloneCommand":      cloneCommand,
	}

	return f
}

func compatibilityMark(c catalog.CompatibilityStatus, palette term.Palette) string {
	if c == catalog.CompatibilityError {
		return palette.Color(term.Red, "!")
	}
	if c == catalog.CompatibilitySupported {
		return palette.Color(term.Green, "✓")
	}
	if c == catalog.CompatibilityUnsupported {
		return palette.Color(term.Red, "✗")
	}
	return ""
}

func cloneCommand(project catalog.ProjectWithCompatibility) string {
	source := project.URL
	if project.Ref != "" {
		source += "#" + project.Ref
	}
	return "topo clone " + source
}
