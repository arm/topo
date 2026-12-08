package parameter_test

import (
	"context"
	"errors"
	"testing"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/parameter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubstitute(t *testing.T) {
	t.Run("substitutes multiple facts in plain text", func(t *testing.T) {
		facts := map[string]fact.Value{
			"target.board.colour": {Type: "string", Text: "red"},
			"target.cpu.cores":    {Type: "integer", Integer: 4},
		}
		evaluate := func(_ context.Context, key string) (fact.Value, error) {
			require.Contains(t, facts, key)
			return facts[key], nil
		}

		got, err := parameter.Substitute(t.Context(), "Board: {{ target.board.colour }}, cores: {{target.cpu.cores}}.", evaluate)

		require.NoError(t, err)
		assert.Equal(t, "Board: red, cores: 4.", got)
	})

	t.Run("leaves text without placeholders unchanged", func(t *testing.T) {
		input := "literal } braces"

		got, err := parameter.Substitute(t.Context(), input, func(_ context.Context, key string) (fact.Value, error) {
			t.Fatalf("unexpected lookup of %q", key)
			return fact.Value{}, nil
		})

		require.NoError(t, err)
		assert.Equal(t, input, got)
	})

	t.Run("reports an unclosed placeholder", func(t *testing.T) {
		_, err := parameter.Substitute(t.Context(), "Prefix {{ target.board.colour", func(_ context.Context, key string) (fact.Value, error) {
			t.Fatalf("unexpected lookup of %q", key)
			return fact.Value{}, nil
		})

		assert.ErrorContains(t, err, "unclosed fact placeholder")
	})

	t.Run("wraps the lookup error with the key and returns no partial text", func(t *testing.T) {
		missing := errors.New("fact not found")
		evaluate := func(context.Context, string) (fact.Value, error) { return fact.Value{}, missing }

		got, err := parameter.Substitute(t.Context(), "Prefix {{ target.board.colour }}", evaluate)

		assert.ErrorIs(t, err, missing)
		assert.ErrorContains(t, err, `couldn't substitute "target.board.colour": fact not found`)
		assert.Empty(t, got)
	})
}
