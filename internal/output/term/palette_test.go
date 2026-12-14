package term_test

import (
	"testing"

	"github.com/arm/topo/internal/output/term"
	"github.com/stretchr/testify/assert"
)

func TestPalette(t *testing.T) {
	t.Run("Link", func(t *testing.T) {
		const url = "https://example.com"
		palette := term.Palette{EnableColors: true, EnableHyperlinks: true}

		for _, test := range []struct {
			name    string
			palette term.Palette
			url     string
			want    string
		}{
			{"styles the link when enabled", palette, url, "\x1b]8;;" + url + "\x1b\\\x1b[34m\x1b[4mfoobar\x1b[0m\x1b]8;;\x1b\\"},
			{"returns the label when hyperlinks are disabled", term.Palette{EnableColors: true}, url, "foobar"},
			{"returns the label when the URL is empty", palette, "", "foobar"},
		} {
			t.Run(test.name, func(t *testing.T) {
				got := test.palette.Link("foobar", test.url)

				assert.Equal(t, test.want, got)
			})
		}
	})

	t.Run("applies ANSI colors when enabled", func(t *testing.T) {
		palette := term.Palette{EnableColors: true}

		got := palette.Color(term.Green, "text")

		assert.Equal(t, "\x1b[32mtext\x1b[0m", got)
	})

	t.Run("returns text unchanged when disabled", func(t *testing.T) {
		palette := term.Palette{}

		got := palette.Color(term.Green, "text")

		assert.Equal(t, "text", got)
	})

	t.Run("does not style empty text", func(t *testing.T) {
		palette := term.Palette{EnableColors: true}

		got := palette.Color(term.Green, "")

		assert.Empty(t, got)
	})
}
