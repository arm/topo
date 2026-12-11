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
	for _, test := range []struct {
		name  string
		value any
	}{
		{"object", map[string]any{"total": int64(4096)}},
		{"list", []string{"asimd", "sve"}},
		{"null", nil},
	} {
		t.Run("rejects a "+test.name+" without returning partial text", func(t *testing.T) {
			evaluate := func(context.Context, string) (any, error) { return test.value, nil }

			got, err := parameter.Substitute(t.Context(), "Prefix {{ target.value }}", evaluate)

			require.ErrorContains(t, err, `couldn't substitute "target.value": expected a scalar value`)
			assert.Empty(t, got)
		})
	}

	t.Run("substitutes multiple facts in plain text", func(t *testing.T) {
		facts := map[string]any{
			"target.board.colour": "red",
			"target.cpu[0].cores": int64(4),
		}
		evaluate := func(_ context.Context, key string) (any, error) {
			require.Contains(t, facts, key)
			return facts[key], nil
		}

		got, err := parameter.Substitute(t.Context(), "Board: {{ target.board.colour }}, cores: {{target.cpu[0].cores}}.", evaluate)

		require.NoError(t, err)
		assert.Equal(t, "Board: red, cores: 4.", got)
	})

	t.Run("leaves text without placeholders unchanged", func(t *testing.T) {
		input := "literal } braces"

		got, err := parameter.Substitute(t.Context(), input, func(_ context.Context, key string) (any, error) {
			t.Fatalf("unexpected lookup of %q", key)
			return nil, nil
		})

		require.NoError(t, err)
		assert.Equal(t, input, got)
	})

	t.Run("reports an unclosed placeholder", func(t *testing.T) {
		_, err := parameter.Substitute(t.Context(), "Prefix {{ target.board.colour", func(_ context.Context, key string) (any, error) {
			t.Fatalf("unexpected lookup of %q", key)
			return nil, nil
		})

		assert.ErrorContains(t, err, "unclosed fact placeholder")
	})

	t.Run("wraps the lookup error with the key and returns no partial text", func(t *testing.T) {
		missing := errors.New("fact not found")
		evaluate := func(context.Context, string) (any, error) { return nil, missing }

		got, err := parameter.Substitute(t.Context(), "Prefix {{ target.board.colour }}", evaluate)

		assert.ErrorIs(t, err, missing)
		assert.ErrorContains(t, err, `couldn't substitute "target.board.colour": fact not found`)
		assert.Empty(t, got)
	})
}
