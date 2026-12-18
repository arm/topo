package term

import (
	"io"
	"os"
)

const (
	Reset   = "\033[0m"
	Bold    = "\033[1m"
	Dim     = "\033[2;90m"
	Gray    = "\033[90m"
	White   = "\033[37m"
	Green   = "\033[32m"
	Yellow  = "\033[33m"
	Blue    = "\033[34m"
	Cyan    = "\033[36m"
	Magenta = "\033[35m"
	Red     = "\033[31m"

	underline        = "\033[4m"
	hyperlinkPrefix  = "\033]8;;"
	stringTerminator = "\033\\"
	hyperlinkEnd     = hyperlinkPrefix + stringTerminator
)

type Palette struct {
	EnableColors     bool
	EnableHyperlinks bool
}

func NewPaletteFor(w io.Writer) Palette {
	allowColor := os.Getenv("NO_COLOR") == "" && IsTerminal(w)
	allowHyperlinks := os.Getenv("TERM") != "dumb" && allowColor
	return Palette{EnableColors: allowColor, EnableHyperlinks: allowHyperlinks}
}

// Link keeps the label readable when output is redirected.
func (p Palette) Link(label, url string) string {
	if !p.EnableHyperlinks || url == "" {
		return label
	}
	return hyperlinkPrefix + url + stringTerminator + p.Color(Blue+underline, label) + hyperlinkEnd
}

func (p Palette) Color(code, text string) string {
	if !p.EnableColors || text == "" {
		return text
	}

	return code + text + Reset
}
