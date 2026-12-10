package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/gi8lino/warden-webui/internal/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testSetupToken authorizes bootstrap requests in authentication tests.
const testSetupToken = "long-test-setup-token-0123456789abcdef"

// authStore creates an isolated administrator store for authentication tests.
func authStore(t *testing.T) *sqlite.Store {
	t.Helper()

	store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "warden-webui.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	return store
}

// testLogger discards authentication diagnostics unless a test explicitly captures them.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// localConfig supplies the deployment settings for password authentication tests.
func localConfig() Config {
	return Config{
		Logger:          testLogger(),
		PublicURL:       "http://127.0.0.1:8082",
		Mode:            appkitauth.ModeLocal,
		SessionLifetime: time.Hour,
		SetupToken:      testSetupToken,
	}
}

func TestNew(t *testing.T) {
	t.Parallel()

	t.Run("rejects missing logger", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.Logger = nil
		_, err := New(t.Context(), cfg, authStore(t))

		require.ErrorContains(t, err, "authentication logger is required")
	})

	t.Run("rejects unauthenticated mode", func(t *testing.T) {
		t.Parallel()

		mode := appkitauth.ModeNone
		cfg := localConfig()
		cfg.Mode = mode
		_, err := New(t.Context(), cfg, authStore(t))

		require.ErrorContains(t, err, "unauthenticated mode is not supported")
	})

	t.Run("rejects unknown mode", func(t *testing.T) {
		t.Parallel()

		mode := appkitauth.Mode("unsupported")
		cfg := localConfig()
		cfg.Mode = mode
		_, err := New(t.Context(), cfg, authStore(t))

		require.ErrorContains(t, err, "unsupported authentication mode")
	})

	t.Run("defaults to local mode", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)
		assert.Equal(t, appkitauth.ModeLocal, service.Mode())
		assert.True(t, service.SetupRequired())
	})

	t.Run("requires a bootstrap token before initial local setup", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.SetupToken = ""
		_, err := New(t.Context(), cfg, authStore(t))

		require.ErrorContains(t, err, "setup-token must be at least 32 bytes")
	})

	t.Run("rejects a 31-byte setup token", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.SetupToken = strings.Repeat("a", 31)
		_, err := New(t.Context(), cfg, authStore(t))

		require.ErrorContains(t, err, "setup-token must be at least 32 bytes")
	})

	t.Run("accepts a 32-byte setup token", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.SetupToken = strings.Repeat("a", 32)
		service, err := New(t.Context(), cfg, authStore(t))

		require.NoError(t, err)
		assert.True(t, service.SetupRequired())
	})

	t.Run("measures setup token length in bytes", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.SetupToken = strings.Repeat("é", 16)
		service, err := New(t.Context(), cfg, authStore(t))

		require.NoError(t, err)
		assert.True(t, service.SetupRequired())
	})

	t.Run("permits an existing local administrator without a setup token", func(t *testing.T) {
		t.Parallel()

		store := authStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))

		cfg := localConfig()
		cfg.SetupToken = ""
		_, err := New(t.Context(), cfg, store)
		require.NoError(t, err)
	})

	t.Run("registration permits external setup without a linked founder or recovery", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.Mode = appkitauth.ModeProxy
		cfg.Proxy = testProxyConfig()
		cfg.AdminGroups = []string{"admins"}
		cfg.AllowUserRegistration = true
		service, err := New(t.Context(), cfg, authStore(t))
		require.NoError(t, err)

		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/setup", nil)
		require.NoError(t, service.SetupLocal(response, request, testSetupToken, "founder", "correct-password"))
		assert.Empty(t, response.Result().Cookies())
		assert.False(t, service.SetupRequired())

		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("X-Forwarded-User", "alice")
		request.Header.Set("X-Forwarded-Groups", "admins")
		user, err := service.Authenticate(request)
		require.NoError(t, err)
		assert.Equal(t, "alice", user.Name)
	})

	t.Run("rejects fresh external setup without registration or recovery", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.Mode = appkitauth.ModeProxy
		cfg.Proxy = testProxyConfig()
		cfg.AdminGroups = []string{"admins"}
		_, err := New(t.Context(), cfg, authStore(t))

		require.ErrorContains(t, err, "initial external setup requires --local-login or --allow-user-registration")
	})

	t.Run("requires repository", func(t *testing.T) {
		t.Parallel()

		_, err := New(t.Context(), localConfig(), nil)

		require.ErrorContains(t, err, "repository")
	})
}

// TestSetupState verifies that request-time state is cached while initial writes stay atomic.
func TestSetupState(t *testing.T) {
	t.Parallel()

	t.Run("fresh installation starts with setup enabled", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)
		assert.True(t, service.SetupRequired())
	})

	t.Run("setup state remains available without a database query", func(t *testing.T) {
		t.Parallel()

		store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cached.db"))
		require.NoError(t, err)

		service, err := New(t.Context(), localConfig(), store)
		require.NoError(t, err)
		require.NoError(t, store.Close())

		assert.True(t, service.SetupRequired())
	})

	t.Run("successful database commit immediately disables setup", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)

		request := httptest.NewRequest(http.MethodPost, "/setup", nil)
		require.NoError(t, service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "admin", "correct-password"))
		assert.False(t, service.SetupRequired())
		require.ErrorIs(t, service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "other", "other-password"), accounts.ErrSetupComplete)
	})

	t.Run("stale service synchronizes after another service completes setup", func(t *testing.T) {
		t.Parallel()

		store := authStore(t)
		first, err := New(t.Context(), localConfig(), store)
		require.NoError(t, err)

		second, err := New(t.Context(), localConfig(), store)
		require.NoError(t, err)
		require.True(t, second.SetupRequired())

		request := httptest.NewRequest(http.MethodPost, "/setup", nil)
		require.NoError(t, first.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "admin", "correct-password"))
		assert.False(t, first.SetupRequired())
		assert.True(t, second.SetupRequired(), "other instances cache their own startup state")

		require.ErrorIs(t, second.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "other", "other-password"), accounts.ErrSetupComplete)
		assert.False(t, second.SetupRequired())
	})

	t.Run("simultaneous submissions create exactly one administrator", func(t *testing.T) {
		t.Parallel()

		store := authStore(t)
		service, err := New(t.Context(), localConfig(), store)
		require.NoError(t, err)

		start := make(chan struct{})
		results := make(chan error, 2)
		for _, name := range []string{"first", "second"} {
			go func() {
				<-start
				request := httptest.NewRequest(http.MethodPost, "/setup", nil).WithContext(t.Context())
				results <- service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, name, "correct-password")
			}()
		}

		close(start)

		successes, conflicts := 0, 0
		for range 2 {
			err := <-results
			switch {
			case err == nil:
				successes++
			case errors.Is(err, accounts.ErrSetupComplete):
				conflicts++
			default:
				assert.NoError(t, err)
			}
		}

		assert.Equal(t, 1, successes)
		assert.Equal(t, 1, conflicts)
		assert.False(t, service.SetupRequired())

		users, err := store.LocalUsers(t.Context())
		require.NoError(t, err)
		require.Len(t, users, 1)
	})

	t.Run("session failure after commit leaves setup disabled and login available", func(t *testing.T) {
		t.Parallel()

		store := authStore(t)
		failure := errors.New("session persistence unavailable")
		repository := &failingLocalSessionRepository{
			Repository: store,
			err:        failure,
		}
		service, err := New(t.Context(), localConfig(), repository)
		require.NoError(t, err)

		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/setup", nil).WithContext(t.Context())
		err = service.SetupLocal(response, request, testSetupToken, "admin", "correct-password")

		require.ErrorIs(t, err, failure)
		assert.Empty(t, response.Result().Cookies())
		assert.False(t, service.SetupRequired())

		required, err := store.SetupRequired(t.Context())
		require.NoError(t, err)
		assert.False(t, required)
		require.ErrorIs(t, service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "other", "correct-password"), accounts.ErrSetupComplete)

		// Once session persistence recovers, the committed administrator can sign in.
		repository.err = nil
		login := httptest.NewRecorder()
		require.NoError(t, service.SignInLocal(login, request, "admin", "correct-password"))
		require.Len(t, login.Result().Cookies(), 1)

		authenticated := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(t.Context())
		authenticated.AddCookie(login.Result().Cookies()[0])
		user, err := service.Authenticate(authenticated)
		require.NoError(t, err)
		assert.Equal(t, "admin", user.Name)
	})

	t.Run("initialized installation starts disabled without a setup token", func(t *testing.T) {
		t.Parallel()

		store := authStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", "hash"))

		cfg := localConfig()
		cfg.SetupToken = ""

		service, err := New(t.Context(), cfg, store)
		require.NoError(t, err)
		assert.False(t, service.SetupRequired())
	})
}

// failingLocalSessionRepository injects a local session-write failure while preserving other persistence operations.
type failingLocalSessionRepository struct {
	// Repository delegates account and session operations to the real database.
	Repository
	// err is the failure returned during local session creation until persistence recovers.
	err error
}

// CreateLocalSession simulates unavailable session persistence or delegates to the credential-bound insertion.
func (s *failingLocalSessionRepository) CreateLocalSession(ctx context.Context, tokenHash, username, credentialHash string, expires time.Time) error {
	if s.err != nil {
		return s.err
	}

	return s.Repository.CreateLocalSession(ctx, tokenHash, username, credentialHash, expires)
}

func TestProxyRecoveryLogin(t *testing.T) {
	t.Parallel()

	cfg := localConfig()
	cfg.Mode = appkitauth.ModeProxy
	cfg.Proxy = testProxyConfig()
	cfg.AdminGroups = []string{"admins"}
	cfg.LocalLogin = true
	cfg.AllowUserRegistration = true
	service, err := New(t.Context(), cfg, authStore(t))
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodPost, "/setup", nil)
	require.NoError(t, service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "founder", "correct-password"))

	response := httptest.NewRecorder()
	require.NoError(t, service.SignInLocal(response, request, "founder", "correct-password"))
	cookies := response.Result().Cookies()
	require.Len(t, cookies, 1)

	// A recovery session does not depend on the external proxy's identity headers.
	authenticated := httptest.NewRequest(http.MethodGet, "/", nil)
	authenticated.AddCookie(cookies[0])
	user, err := service.Authenticate(authenticated)
	require.NoError(t, err)
	assert.True(t, user.Local)
	assert.Equal(t, "founder", user.Name)
	require.NoError(t, service.Accounts.CreateLocalUser(t.Context(), user, "recovery-admin", "correct-password"))

	service.recovery = false
	_, err = service.Authenticate(authenticated)
	require.ErrorIs(t, err, appkitauth.ErrUnauthenticated)
}
