package term_test

import (
	"testing"

	"github.com/arm/topo/internal/output/style"
	"github.com/arm/topo/internal/output/term"
	"github.com/stretchr/testify/assert"
)

func TestRenderer(t *testing.T) {
	t.Run("Link", func(t *testing.T) {
		const url = "https://example.com"
		renderer := term.Renderer{EnableColors: true, EnableHyperlinks: true}

		for _, test := range []struct {
			name     string
			renderer term.Renderer
			url      string
			want     string
		}{
			{"styles the link when enabled", renderer, url, "\x1b]8;;" + url + "\x1b\\\x1b[34m\x1b[4mfoobar\x1b[0m\x1b]8;;\x1b\\"},
			{"returns the label when hyperlinks are disabled", term.Renderer{EnableColors: true}, url, "foobar"},
			{"returns the label when the URL is empty", renderer, "", "foobar"},
		} {
			t.Run(test.name, func(t *testing.T) {
				got := test.renderer.Link("foobar", test.url)

				assert.Equal(t, test.want, got)
			})
		}
	})

	t.Run("applies ANSI styles when enabled", func(t *testing.T) {
		renderer := term.Renderer{EnableColors: true}

		got := renderer.Style(style.Success, "text")

		assert.Equal(t, "\x1b[32mtext\x1b[0m", got)
	})

	t.Run("returns text unchanged when disabled", func(t *testing.T) {
		renderer := term.Renderer{}

		got := renderer.Style(style.Success, "text")

		assert.Equal(t, "text", got)
	})

	t.Run("does not style empty text", func(t *testing.T) {
		renderer := term.Renderer{EnableColors: true}

		got := renderer.Style(style.Success, "")

		assert.Empty(t, got)
	})
}
