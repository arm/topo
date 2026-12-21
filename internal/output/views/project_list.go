package views

import (
	"strings"
	"text/template"

	"github.com/arm/topo/internal/catalog"
	"github.com/arm/topo/internal/output/term"
)

type ProjectList []catalog.ProjectWithCompatibility

const projectWidth = 68

const projectListTemplate = `{{ range $i, $_ := . }}{{ if $i }}
{{ divider }}

{{ end }}{{ bold .Name }}
{{- if .Description }}

{{ wrap .Description }}
{{- end }}
{{- if .Features }}

{{ label "Features:" }}
  {{- if .CheckedFeatures }}
    {{- range .CheckedFeatures }}
  {{ if .Compatibility }}{{ compatibilityMark .Compatibility }} {{ end }}{{ .Feature }}
    {{- end }}
  {{- else }}
    {{- range .Features }}
  {{ . }}
    {{- end }}
  {{- end }}
{{- end }}
{{- if .Requirements }}

{{ label "Requirements:" }}
  {{- if .CheckedRequirements }}
    {{- range .CheckedRequirements }}
   {{ if .Compatibility }}{{ compatibilityMark .Compatibility }} {{ end }}{{ or .Description .Condition }}
      {{- if .Error }}
{{ indentError .Error }}
      {{- end }}
    {{- end }}
  {{- else }}
    {{- range .Requirements }}
   {{ or .Description .Condition }}
    {{- end }}
  {{- end }}
{{- end }}

{{ label "Clone:" }}
  topo clone {{ cloneSource . }}
{{ end }}`

func (r ProjectList) AsJSON() (string, error) {
	return asJSON(r)
}

func (r ProjectList) AsPlain(palette term.Palette) (string, error) {
	funcMap := getFuncMap(palette)
	funcMap["wrap"] = formatProjectDescription
	funcMap["divider"] = func() string { return palette.Color(term.Dim, strings.Repeat("─", projectWidth)) }
	funcMap["indentError"] = func(s string) string { return "       " + strings.ReplaceAll(s, "\n", "\n       ") }
	funcMap["compatibilityMark"] = func(c catalog.CompatibilityStatus) string { return compatibilityMark(c, palette) }
	funcMap["cloneSource"] = cloneSource
	tmpl, err := template.
		New("projectsList").
		Funcs(funcMap).
		Parse(projectListTemplate)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, r); err != nil {
		return "", err
	}

	return buf.String(), nil
}
