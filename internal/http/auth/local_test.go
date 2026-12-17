package auth

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/local"
	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalAuthentication(t *testing.T) {
	t.Parallel()

	t.Run("setup signs in with a secure scoped cookie", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.RoutePrefix = "/ui"
		cfg.PublicURL = "https://warden.example/ui"
		service, err := New(t.Context(), cfg, authStore(t))
		require.NoError(t, err)

		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/ui/setup", nil)
		require.NoError(t, service.SetupLocal(recorder, request, testSetupToken, "admin", "correct-password"))

		cookies := recorder.Result().Cookies()
		require.Len(t, cookies, 1)

		cookie := cookies[0]
		assert.Equal(t, cookieName, cookie.Name)
		assert.Equal(t, "/ui", cookie.Path)
		assert.True(t, cookie.HttpOnly)
		assert.True(t, cookie.Secure)
		assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)

		authenticated := httptest.NewRequest(http.MethodGet, "/ui/", nil)
		authenticated.AddCookie(cookie)
		user, err := service.Authenticate(authenticated)
		require.NoError(t, err)
		assert.Equal(t, "admin", user.Name)
		assert.True(t, user.Local)
	})

	t.Run("incorrect bootstrap token cannot create an administrator", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)

		err = service.SetupLocal(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/setup", nil), "wrong", "admin", "correct-password")

		require.ErrorIs(t, err, appkitauth.ErrForbidden)
		assert.True(t, service.SetupRequired())
	})

	t.Run("setup cannot be repeated", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)

		request := httptest.NewRequest(http.MethodPost, "/setup", nil)
		require.NoError(t, service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "admin", "correct-password"))

		err = service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "second", "other-password")

		require.ErrorIs(t, err, accounts.ErrSetupComplete)
	})

	t.Run("wrong password is rejected without a cookie", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)

		request := httptest.NewRequest(http.MethodPost, "/setup", nil)
		require.NoError(t, service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "admin", "correct-password"))

		recorder := httptest.NewRecorder()
		err = service.SignInLocal(recorder, request, "admin", "incorrect")

		require.ErrorIs(t, err, appkitauth.ErrInvalidCredentials)
		assert.Empty(t, recorder.Result().Cookies())
	})

	t.Run("password change revokes all existing local sessions", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)

		request := httptest.NewRequest(http.MethodPost, "/setup", nil)
		recorder := httptest.NewRecorder()
		require.NoError(t, service.SetupLocal(recorder, request, testSetupToken, "admin", "correct-password"))

		oldCookie := recorder.Result().Cookies()[0]

		require.NoError(t, service.Accounts.ChangeLocalPassword(t.Context(), User{
			Name:  "admin",
			Local: true,
		}, "correct-password", "new-password-2026"))

		oldRequest := httptest.NewRequest(http.MethodGet, "/", nil)
		oldRequest.AddCookie(oldCookie)
		_, err = service.Authenticate(oldRequest)

		require.ErrorIs(t, err, appkitauth.ErrUnauthenticated)
		require.ErrorIs(t, service.SignInLocal(httptest.NewRecorder(), request, "admin", "correct-password"), appkitauth.ErrInvalidCredentials)
		require.NoError(t, service.SignInLocal(httptest.NewRecorder(), request, "admin", "new-password-2026"))
	})

	t.Run("rejects short password", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)

		err = service.SetupLocal(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/setup", nil), testSetupToken, "admin", "short")

		require.ErrorIs(t, err, accounts.ErrInvalidLocalInput)
	})

	t.Run("cannot begin OIDC in local mode", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)

		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/login", nil)

		require.ErrorIs(t, service.BeginOIDC(recorder, request), appkitauth.ErrForbidden)
		require.ErrorIs(t, service.CompleteOIDC(recorder, request), appkitauth.ErrForbidden)
	})

	t.Run("rotated local cookie is revoked on logout", func(t *testing.T) {
		t.Parallel()

		service, err := New(t.Context(), localConfig(), authStore(t))
		require.NoError(t, err)

		setup := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/setup", nil)
		require.NoError(t, service.SetupLocal(setup, request, testSetupToken, "admin", "correct-password"))

		authenticated := httptest.NewRequest(http.MethodGet, "/", nil)
		authenticated.AddCookie(setup.Result().Cookies()[0])
		require.NoError(t, service.Logout(httptest.NewRecorder(), authenticated))

		_, err = service.Authenticate(authenticated)

		require.ErrorIs(t, err, appkitauth.ErrUnauthenticated)
	})
}

func TestSetupLocalDiagnostics(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	cfg := localConfig()
	cfg.Logger = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	service, err := New(t.Context(), cfg, authStore(t))
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodPost, "/setup", nil)
	err = service.SetupLocal(httptest.NewRecorder(), request, "wrong-private-token", "private-user", "private-password")
	require.ErrorIs(t, err, appkitauth.ErrForbidden)
	assert.Contains(t, logs.String(), `"reason":"invalid_setup_authorization"`)
	assert.True(t, service.SetupRequired())

	require.NoError(t, service.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "private-user", "private-password"))
	assert.Contains(t, logs.String(), `"event":"initial_setup_completed"`)
	assert.False(t, service.SetupRequired())
	assert.NotContains(t, logs.String(), testSetupToken)
	assert.NotContains(t, logs.String(), "wrong-private-token")
	assert.NotContains(t, logs.String(), "private-user")
	assert.NotContains(t, logs.String(), "private-password")
}

func TestSignInLocalDiagnostics(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	cfg := localConfig()
	cfg.Logger = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	service, err := New(t.Context(), cfg, authStore(t))
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodPost, "/login", nil)
	err = service.SignInLocal(httptest.NewRecorder(), request, "private-user", "private-password")

	require.ErrorIs(t, err, appkitauth.ErrInvalidCredentials)
	assert.Contains(t, logs.String(), `"reason":"credentials_rejected"`)
	assert.NotContains(t, logs.String(), "private-user")
	assert.NotContains(t, logs.String(), "private-password")
}

// rotatingSessionRepository rotates the credential at the session issuance boundary.
type rotatingSessionRepository struct {
	// Repository handles all operations except the simulated session race.
	Repository
	// replacement is the bcrypt hash of the new credential.
	replacement string
}

// CreateLocalSession simulates a password change after verification but before session persistence.
func (s rotatingSessionRepository) CreateLocalSession(ctx context.Context, tokenHash, username, credentialHash string, expires time.Time) error {
	if err := s.ChangePassword(ctx, username, credentialHash, s.replacement); err != nil {
		return err
	}

	return s.Repository.CreateLocalSession(ctx, tokenHash, username, credentialHash, expires)
}

func TestSignInRejectsPasswordRotatedBeforeSessionCreation(t *testing.T) {
	t.Parallel()

	store := authStore(t)
	oldHash, err := local.HashPassword("correct-password")
	require.NoError(t, err)
	newHash, err := local.HashPassword("replacement-password")
	require.NoError(t, err)
	require.NoError(t, store.CreateInitialAdministrator(t.Context(), "admin", oldHash))

	service, err := New(t.Context(), localConfig(), rotatingSessionRepository{
		Repository:  store,
		replacement: newHash,
	})
	require.NoError(t, err)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/login", nil)
	err = service.SignInLocal(response, request, "admin", "correct-password")
	require.ErrorIs(t, err, appkitauth.ErrInvalidCredentials)
	assert.Empty(t, response.Result().Cookies())

	fresh, err := New(t.Context(), localConfig(), store)
	require.NoError(t, err)
	require.NoError(t, fresh.SignInLocal(httptest.NewRecorder(), request, "admin", "replacement-password"))
}
