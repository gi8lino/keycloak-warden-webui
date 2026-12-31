package endpoint

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCursorQuery(t *testing.T) {
	t.Parallel()

	t.Run("allows omitted cursor", func(t *testing.T) {
		t.Parallel()

		values, before, err := parseCursorQuery("status=pending", "before-number", "status")
		require.NoError(t, err)
		assert.Zero(t, before)
		assert.Equal(t, "pending", values.Get("status"))
	})

	t.Run("accepts positive cursor", func(t *testing.T) {
		t.Parallel()

		_, before, err := parseCursorQuery("before-number=12", "before-number")
		require.NoError(t, err)
		assert.EqualValues(t, 12, before)
	})

	t.Run("rejects empty cursor", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseCursorQuery("before-number=", "before-number")
		require.Error(t, err)
	})

	t.Run("rejects nonpositive cursor", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseCursorQuery("before-number=0", "before-number")
		require.Error(t, err)
	})

	t.Run("rejects overflowing cursor", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseCursorQuery("before-number=9223372036854775808", "before-number")
		require.Error(t, err)
	})

	t.Run("rejects duplicate filters", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseCursorQuery("status=pending&status=delivered", "before-number", "status")
		require.Error(t, err)
	})

	t.Run("rejects unsupported filters", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseCursorQuery("page=1", "before-number")
		require.Error(t, err)
	})
}

func TestParseIDCursorQuery(t *testing.T) {
	t.Parallel()

	t.Run("allows omitted cursor", func(t *testing.T) {
		t.Parallel()

		values, before, err := parseIDCursorQuery("rule=brute-force", "rule")
		require.NoError(t, err)
		assert.Empty(t, before)
		assert.Equal(t, "brute-force", values.Get("rule"))
	})

	t.Run("accepts a UUIDv7 cursor", func(t *testing.T) {
		t.Parallel()

		id := "018f1234-5678-7000-8000-000000000001"
		_, before, err := parseIDCursorQuery("before-id="+id, "rule")
		require.NoError(t, err)
		assert.Equal(t, id, before)
	})

	t.Run("rejects empty cursor", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseIDCursorQuery("before-id=")
		require.Error(t, err)
	})

	t.Run("rejects malformed cursor", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseIDCursorQuery("before-id=invalid")
		require.Error(t, err)
	})

	t.Run("rejects duplicate cursors", func(t *testing.T) {
		t.Parallel()

		id := "018f1234-5678-7000-8000-000000000001"
		_, _, err := parseIDCursorQuery("before-id=" + id + "&before-id=" + id)
		require.Error(t, err)
	})

	t.Run("rejects unsupported filters", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseIDCursorQuery("page=2", "rule")
		require.Error(t, err)
	})
}

func TestCursorPageLinks(t *testing.T) {
	t.Parallel()
	second, _, err := parseCursorQuery("before-number=20&status=pending", "before-number", "status")
	require.NoError(t, err)
	nav := cursorLinks("/ui", "/attempts", "before-number", "10", second)
	assert.Equal(t, 2, nav.Page)
	assert.Equal(t, "/ui/attempts?status=pending", nav.Previous)
	next, err := url.Parse(nav.Next)
	require.NoError(t, err)
	third, before, err := parseCursorQuery(next.RawQuery, "before-number", "status")
	require.NoError(t, err)
	assert.EqualValues(t, 10, before)
	nav = cursorLinks("/ui", "/attempts", "before-number", "", third)
	assert.Equal(t, 3, nav.Page)
	assert.Empty(t, nav.Next)
	assert.Equal(t, "/ui/attempts?before-number=20&status=pending", nav.Previous)
	assert.Equal(t, "/ui/attempts?status=pending", nav.First)
}
