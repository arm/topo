package views

import (
	"bytes"
	"text/tabwriter"
	"text/template"

	"github.com/arm/topo/internal/output/term"
)

type Container struct {
	ID               string `json:"id"`
	Names            string `json:"names"`
	Service          string `json:"service"`
	Image            string `json:"image"`
	State            string `json:"state"`
	Status           string `json:"status"`
	ProcessingDomain string `json:"processingDomain"`
	Address          string `json:"address"`
}

type ContainerList struct {
	Containers []Container `json:"containers"`
}

const containerListTemplate = `Container ID	Service	Names	Image	Status	Processing Domain	Address
{{- range .}}
{{.ID}}	{{.Service}}	{{.Names}}	{{.Image}}	{{.Status}}	{{.ProcessingDomain}}	{{.Address}}
{{- end }}`

func (r ContainerList) AsPlain(_ term.Renderer) (string, error) {
	tmpl, err := template.
		New("ps").
		Parse(containerListTemplate)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	const columnPadding = 3
	w := tabwriter.NewWriter(&buf, 0, 0, columnPadding, ' ', 0)
	if err := tmpl.Execute(w, r.Containers); err != nil {
		return "", err
	}
	err = w.Flush()
	if err != nil {
		return "", err
	}

	return buf.String(), nil
}

func (r ContainerList) AsJSON() (string, error) {
	return asJSON(r)
}
