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
  {{ if .Compatibility }}{{ compatibilityMark .Compatibility }} {{ end }}{{ or .Description .Expression }}
      {{- if .Error }}
{{ white (indentError (printf "Error: %s" .Error)) }}
      {{- end }}
    {{- end }}
  {{- else }}
    {{- range .Requirements }}
  {{ or .Description .Expression }}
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

func wrapProjectDescription(description string) string {
	paragraphs := strings.Split(strings.TrimSpace(description), "\n\n")
	for i, paragraph := range paragraphs {
		if !strings.Contains(paragraph, "\n- ") && !strings.Contains(paragraph, "\n* ") {
			paragraphs[i] = strings.ReplaceAll(paragraph, "\n", " ")
		}
	}
	return term.WrapText(strings.Join(paragraphs, "\n\n"), projectWidth, 0)
}
