package views

import (
	"fmt"
	"strings"
	"text/template"

	"github.com/arm/topo/internal/expression"
	"github.com/arm/topo/internal/fact/schema"
	"github.com/arm/topo/internal/output/style"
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

{{ if eq .VulkanDevice nil }}{{ header "Vulkan devices (unavailable)" }}
 {{ detail "Check that vulkaninfo is installed and working on the target." }}
{{- else }}{{ header (printf "Vulkan devices (%d)" (len .VulkanDevice)) }}{{ end }}
{{- range $i, $device := .VulkanDevice }}
  {{- $path := printf "target.vulkan_device[%d]" $i }}
  {{- if $i }}{{ "\n" }}{{ end }}
{{ factLine " Name:        " (print $path ".name") }}
{{ factLine " Type:        " (print $path ".type") }}
{{ hexIDLine " Vendor ID:   " (print $path ".vendor_id") $device.VendorID }}
{{ hexIDLine " Device ID:   " (print $path ".device_id") $device.DeviceID }}
{{- end }}
`

func (d TargetDescription) AsPlain(renderer term.Renderer) (string, error) {
	line := func(label, path string, value any) string {
		return fmt.Sprintf("%s%v  %s", renderer.Style(style.Secondary, label), value, renderer.Style(style.Subtle, path))
	}
	funcs := template.FuncMap{
		"header": func(s string) string { return term.Header(s, renderer) },
		"detail": func(s string) string { return renderer.Style(style.Secondary, s) },
		"hexIDLine": func(label, path string, id int64) string {
			return line(label, path, fmt.Sprintf("0x%04x", id))
		},
		"factLine": func(label, path string) (string, error) {
			value, err := expression.Evaluate(path, d.Target)
			if err != nil {
				return "", err
			}
			if items, ok := value.([]string); ok {
				value = itemCount(len(items))
			}
			return line(label, path, value), nil
		},
		"featureLines": func(features []string) []string {
			return featureLines(renderer, features, d.AllFeatures)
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

func featureLines(renderer term.Renderer, features []string, all bool) []string {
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
		label := renderer.Link(name, doc.url)
		if doc.description != "" {
			label += strings.Repeat(" ", width-len(name)) + " - " + doc.description
		}
		lines = append(lines, label)
	}
	if hidden := len(features) - len(lines); hidden > 0 {
		lines = append(lines, renderer.Style(style.Secondary, fmt.Sprintf("… %d more (use -a to show all)", hidden)))
	}
	return lines
}
