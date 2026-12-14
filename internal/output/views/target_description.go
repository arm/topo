package views

import (
	"fmt"
	"strings"
	"text/template"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact/schema"
	"github.com/arm/topo/internal/output/term"
)

type TargetDescription struct {
	Target      *schema.Target
	AllFeatures bool
}

func (d TargetDescription) AsJSON() (string, error) {
	return asJSON(d.Target)
}

const targetDescriptionTemplate = `
{{- header (printf "CPUs (%d)" (len .CPU)) }}
{{- range $i, $cpu := .CPU }}
  {{- $path := printf "target.cpu[%d]" $i }}
  {{- if $i }}{{ "\n" }}{{ end }}
{{ factLine " Name:     " (print $path ".name") }}
{{ factLine " Cores:    " (print $path ".cores") }}
{{ factLine " Features: " (print $path ".features") }}
  {{- range featureLines $cpu.Features }}
   {{ . }}
  {{- end }}
{{- end }}

{{ header "Memory" }}
{{ factLine " Total memory (KiB): " "target.memory.total_kib" }}

{{ header (printf "Remote processors (%d)" (len .Remoteproc)) }}
{{- range $i, $_ := .Remoteproc }}
  {{- if $i }}{{ "\n" }}{{ end }}
{{ factLine " Name: " (printf "target.remoteproc[%d].name" $i) }}
{{- end }}
`

func (d TargetDescription) AsPlain(p term.Palette) (string, error) {
	funcs := template.FuncMap{
		"header": func(s string) string { return term.Header(s, p) },
		"factLine": func(label, path string) (string, error) {
			value, err := expression.Evaluate(path, d.Target)
			if err != nil {
				return "", err
			}
			if items, ok := value.([]string); ok {
				value = itemCount(len(items))
			}
			return fmt.Sprintf("%s%v  %s", p.Color(term.Gray, label), value, p.Color(term.Dim, path)), nil
		},
		"featureLines": func(features []string) []string {
			return featureLines(p, features, d.AllFeatures)
		},
	}
	tmpl, err := template.New("describe").Funcs(funcs).Parse(targetDescriptionTemplate)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, d.Target); err != nil {
		return "", err
	}
	return b.String(), nil
}

func itemCount(n int) string {
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}

func featureLines(p term.Palette, features []string, all bool) []string {
	width := 0
	for _, name := range features {
		if cpuFeatureDocs[name].description != "" {
			width = max(width, len(name))
		}
	}

	var lines []string
	for _, name := range features {
		doc := cpuFeatureDocs[name]
		if !all && doc.description == "" {
			continue
		}
		label := p.Link(name, doc.url)
		if doc.description != "" {
			label += strings.Repeat(" ", width-len(name)) + " - " + doc.description
		}
		lines = append(lines, label)
	}
	if hidden := len(features) - len(lines); hidden > 0 {
		lines = append(lines, p.Color(term.Gray, fmt.Sprintf("… %d more (use -a to show all)", hidden)))
	}
	return lines
}
