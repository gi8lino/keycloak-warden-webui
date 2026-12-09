package endpoint

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseForm(t *testing.T) {
	t.Parallel()

	t.Run("accepts body fields and repeated selections", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequest(http.MethodPost, "/bans", strings.NewReader("username=operator&destinations=edge&destinations=backup"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		require.NoError(t, parseForm(httptest.NewRecorder(), r))
		assert.Equal(t, "operator", r.PostForm.Get("username"))
		assert.Equal(t, []string{"edge", "backup"}, r.PostForm["destinations"])
	})

	t.Run("rejects credentials in the query string", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequest(http.MethodPost, "/login?password=example", strings.NewReader("username=operator"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		require.ErrorContains(t, parseForm(httptest.NewRecorder(), r), "query parameters")
	})

	t.Run("rejects oversized bodies", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("password="+strings.Repeat("x", maxFormBytes)))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		require.Error(t, parseForm(httptest.NewRecorder(), r))
	})
}
