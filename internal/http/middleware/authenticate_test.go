package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/proxy"
	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/gi8lino/warden-webui/internal/http/auth"
	"github.com/gi8lino/warden-webui/internal/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthenticate(t *testing.T) {
	t.Parallel()

	t.Run("account lookup failure is logged once at the request boundary", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "webui.db"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = store.Close() })
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))
		require.NoError(t, store.LinkIdentity(t.Context(), accounts.IdentityLink{
			Username: "admin",
			Issuer:   "warden-webui-proxy",
			Subject:  "private-subject",
		}))

		cfg := proxy.Defaults()
		cfg.TrustedCIDRs = []string{"127.0.0.1/32"}
		identity, err := auth.New(t.Context(), auth.Config{
			Logger:      logger,
			Mode:        appkitauth.ModeProxy,
			Proxy:       cfg,
			AdminGroups: []string{"admins"},
		}, store)
		require.NoError(t, err)
		require.NoError(t, store.Close())

		request := httptest.NewRequest(http.MethodGet, "/?token=private-query", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("X-Forwarded-User", "private-subject")
		request.Header.Set("X-Forwarded-Groups", "admins")
		request.Header.Set("Authorization", "Bearer private-token")
		recorder := httptest.NewRecorder()

		handler := Authenticate(identity, logger, func(_ *http.Request, w http.ResponseWriter, status int, message string) {
			http.Error(w, message, status)
		})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("unexpected authorization")
		}))
		handler.ServeHTTP(recorder, request)

		assert.Equal(t, http.StatusInternalServerError, recorder.Code)
		assert.Equal(t, "Authentication unavailable.\n", recorder.Body.String())
		assert.Equal(t, 1, strings.Count(logs.String(), `"level":"ERROR"`))
		assert.Contains(t, logs.String(), `"event":"authentication_failed"`)
		assert.NotContains(t, logs.String(), `"event":"external_authorization_failed"`)
		assert.NotContains(t, logs.String(), "private-subject")
		assert.NotContains(t, logs.String(), "private-query")
		assert.NotContains(t, logs.String(), "private-token")
	})
}
