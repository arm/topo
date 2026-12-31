package term

import (
	"io"
	"os"

	"github.com/arm/topo/internal/output/style"
)

const (
	Reset = "\033[0m"

	underline        = "\033[4m"
	hyperlinkPrefix  = "\033]8;;"
	stringTerminator = "\033\\"
	hyperlinkEnd     = hyperlinkPrefix + stringTerminator
)

type Renderer struct {
	EnableColors     bool
	EnableHyperlinks bool
}

func NewRendererFor(w io.Writer) Renderer {
	allowColor := os.Getenv("NO_COLOR") == "" && IsTerminal(w)
	allowHyperlinks := os.Getenv("TERM") != "dumb" && allowColor
	return Renderer{EnableColors: allowColor, EnableHyperlinks: allowHyperlinks}
}

// Link keeps the label readable when output is redirected.
func (r Renderer) Link(label, url string) string {
	if !r.EnableHyperlinks || url == "" {
		return label
	}
	return hyperlinkPrefix + url + stringTerminator + r.Style(style.Link+underline, label) + hyperlinkEnd
}

func (r Renderer) Style(code, text string) string {
	if !r.EnableColors || text == "" {
		return text
	}

	return code + text + Reset
}
