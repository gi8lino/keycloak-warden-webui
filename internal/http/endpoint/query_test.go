package endpoint

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseQueryParams(t *testing.T) {
	t.Parallel()

	t.Run("accepts an omitted query", func(t *testing.T) {
		t.Parallel()

		values, err := parseQueryParams("", "page")
		require.NoError(t, err)
		assert.NotNil(t, values)
		assert.Empty(t, values)
	})

	t.Run("decodes supported single-valued parameters", func(t *testing.T) {
		t.Parallel()

		values, err := parseQueryParams("page=2&destination=edge%2Fproduction", "page", "destination")
		require.NoError(t, err)
		assert.Equal(t, url.Values{"page": {"2"}, "destination": {"edge/production"}}, values)
	})

	t.Run("preserves explicitly empty values", func(t *testing.T) {
		t.Parallel()

		values, err := parseQueryParams("destination=", "destination")
		require.NoError(t, err)
		assert.Equal(t, url.Values{"destination": {""}}, values)
	})

	t.Run("rejects unknown parameters", func(t *testing.T) {
		t.Parallel()

		values, err := parseQueryParams("page=1&unknown=2", "page")
		require.ErrorContains(t, err, `unsupported query parameter "unknown"`)
		assert.Nil(t, values)
	})

	t.Run("rejects repeated parameters", func(t *testing.T) {
		t.Parallel()

		values, err := parseQueryParams("page=1&page=1", "page")
		require.ErrorContains(t, err, `query parameter "page" must occur exactly once`)
		assert.Nil(t, values)
	})

	t.Run("rejects repeated encoded parameter names", func(t *testing.T) {
		t.Parallel()

		values, err := parseQueryParams("page=1&%70age=2", "page")
		require.Error(t, err)
		assert.Nil(t, values)
	})

	t.Run("rejects malformed escape sequences", func(t *testing.T) {
		t.Parallel()

		values, err := parseQueryParams("page=1&destination=%ZZ", "page", "destination")
		require.Error(t, err)
		assert.Nil(t, values)
	})

	t.Run("rejects unescaped semicolons", func(t *testing.T) {
		t.Parallel()

		values, err := parseQueryParams("page=1;destination=edge", "page", "destination")
		require.Error(t, err)
		assert.Nil(t, values)
	})
}
