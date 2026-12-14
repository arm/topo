package views

import (
	"fmt"
	"strings"
	"text/template"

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
{{ factLine " Name:     " $cpu.Name (print $path ".name") }}
{{ factLine " Cores:    " $cpu.Cores (print $path ".cores") }}
{{ factLine " Features: " (itemCount (len $cpu.Features)) (print $path ".features") }}
  {{- range featureLines $cpu.Features }}
   {{ . }}
  {{- end }}
{{- end }}

{{ header "Memory" }}
{{ factLine " Total memory (KiB): " .Memory.Total "target.memory.total" }}

{{ header (printf "Remote processors (%d)" (len .Remoteproc)) }}
{{- range $i, $processor := .Remoteproc }}
  {{- if $i }}{{ "\n" }}{{ end }}
{{ factLine " Name: " $processor.Name (printf "target.remoteproc[%d].name" $i) }}
{{- end }}
`

func (d TargetDescription) AsPlain(p term.Palette) (string, error) {
	funcs := template.FuncMap{
		"header": func(s string) string { return term.Header(s, p) },
		"factLine": func(label string, value any, path string) string {
			return fmt.Sprintf("%s%v  %s", p.Color(term.Gray, label), value, p.Color(term.Dim, path))
		},
		"itemCount": func(n int) string {
			if n == 1 {
				return "1 item"
			}
			return fmt.Sprintf("%d items", n)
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

var featureDocs = map[string]struct{ description, url string }{
	"asimd": {
		description: "Use one Neon instruction to apply the same operation to multiple values in parallel.",
		url:         "https://support.arm.com/documentation/102474/0100/Overview",
	},
	"sve": {
		description: "Write vector loops that adapt to the CPU's vector width.",
		url:         "https://learn.arm.com/learning-paths/servers-and-cloud-computing/sve/sve_basics/#arm-sve",
	},
}

func featureLines(p term.Palette, features []string, all bool) []string {
	width := 0
	for _, name := range features {
		if featureDocs[name].description != "" {
			width = max(width, len(name))
		}
	}

	var lines []string
	for _, name := range features {
		doc := featureDocs[name]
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
