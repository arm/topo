package parameter_test

import (
	"context"
	"errors"
	"testing"

	"github.com/arm/topo/internal/parameter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubstitute(t *testing.T) {
	t.Run("substitutes multiple facts in plain text", func(t *testing.T) {
		facts := map[string]string{
			"target.board.colour": "red",
			"target.cpu[0].cores": "4",
		}
		evaluate := func(_ context.Context, key string) (string, error) {
			require.Contains(t, facts, key)
			return facts[key], nil
		}

		got, err := parameter.Substitute(t.Context(), "Board: {{ target.board.colour }}, cores: {{target.cpu[0].cores}}.", evaluate)

		require.NoError(t, err)
		assert.Equal(t, "Board: red, cores: 4.", got)
	})

	for _, input := range []string{"target.cpu[0].cores", "target.cpu[0].cores * 2", "hello", "", "  literal text  ", "literal } braces"} {
		t.Run("leaves text without placeholders unchanged: "+input, func(t *testing.T) {
			evaluate := func(_ context.Context, key string) (string, error) {
				t.Fatalf("unexpected lookup of %q", key)
				return "", nil
			}

			got, err := parameter.Substitute(t.Context(), input, evaluate)

			require.NoError(t, err)
			assert.Equal(t, input, got)
		})
	}

	t.Run("reports an unclosed placeholder", func(t *testing.T) {
		_, err := parameter.Substitute(t.Context(), "Prefix {{ target.board.colour", func(_ context.Context, key string) (string, error) {
			t.Fatalf("unexpected lookup of %q", key)
			return "", nil
		})

		assert.ErrorContains(t, err, "unclosed fact placeholder")
	})

	t.Run("wraps the lookup error with the key and returns no partial text", func(t *testing.T) {
		missing := errors.New("fact not found")
		evaluate := func(context.Context, string) (string, error) { return "", missing }

		got, err := parameter.Substitute(t.Context(), "Prefix {{ target.board.colour }}", evaluate)

		assert.ErrorIs(t, err, missing)
		assert.ErrorContains(t, err, `couldn't substitute "target.board.colour": fact not found`)
		assert.Empty(t, got)
	})
}
