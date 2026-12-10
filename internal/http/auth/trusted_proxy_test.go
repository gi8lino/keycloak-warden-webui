package auth

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/proxy"
	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// proxyService configures the same trusted ingress settings used by the HTTP adapter.
func proxyService(t *testing.T, logger *slog.Logger) *Service {
	t.Helper()

	mode := appkitauth.ModeProxy
	store := authStore(t)
	require.NoError(t, store.CreateInitialAdministrator(t.Context(), "local-admin", "hash"))
	linkTestIdentity(t, store, accounts.IdentityLink{
		Username: "local-admin",
		Issuer:   proxyIssuer,
		Subject:  "operator",
	})

	service, err := New(t.Context(), Config{
		Logger:      logger,
		Mode:        mode,
		Proxy:       testProxyConfig(),
		AdminGroups: []string{"warden-admins", "platform-admins"},
	}, store)
	require.NoError(t, err)

	return service
}

func TestTrustedProxy(t *testing.T) {
	t.Parallel()

	t.Run("accepts an administrator asserted by a trusted ingress", func(t *testing.T) {
		t.Parallel()

		service := proxyService(t, testLogger())
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("X-Forwarded-User", "operator")
		request.Header.Set("X-Forwarded-Groups", "operators")
		request.Header.Add("X-Forwarded-Groups", "platform-admins")

		user, err := service.Authenticate(request)
		require.NoError(t, err)
		assert.Equal(t, "local-admin", user.Name)

		request.Header.Set("X-Forwarded-User", "local-admin")
		_, err = service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrForbidden)
	})

	t.Run("rejects an untrusted immediate peer", func(t *testing.T) {
		t.Parallel()

		service := proxyService(t, testLogger())
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = "198.51.100.10:12345"
		request.Header.Set("X-Forwarded-User", "operator")
		request.Header.Set("X-Forwarded-Groups", "warden-admins")

		_, err := service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrUnauthenticated)
	})

	t.Run("requires exact administrator group membership", func(t *testing.T) {
		t.Parallel()

		service := proxyService(t, testLogger())
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("X-Forwarded-User", "operator")
		request.Header.Set("X-Forwarded-Groups", "warden-admins-extra")

		_, err := service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrForbidden)
	})

	t.Run("refuses local sign-in and logout in proxy mode", func(t *testing.T) {
		t.Parallel()

		service := proxyService(t, testLogger())
		request := httptest.NewRequest(http.MethodPost, "/login", nil)
		recorder := httptest.NewRecorder()

		require.ErrorIs(t, service.SignInLocal(recorder, request, "admin", "password"), appkitauth.ErrForbidden)
		require.ErrorContains(t, service.Logout(recorder, request), "identity provider")
	})

	t.Run("rejects proxy configurations without trusted peers", func(t *testing.T) {
		t.Parallel()

		mode := appkitauth.ModeProxy
		cfg := testProxyConfig()
		cfg.TrustedCIDRs = nil
		_, err := New(t.Context(), Config{
			Logger:      testLogger(),
			Mode:        mode,
			Proxy:       cfg,
			AdminGroups: []string{"warden-admins"},
		}, authStore(t))

		require.Error(t, err)
	})
}

func TestExternalSetup(t *testing.T) {
	t.Parallel()

	store := authStore(t)
	mode := appkitauth.ModeProxy
	cfg := Config{
		Logger:          testLogger(),
		Mode:            mode,
		Proxy:           testProxyConfig(),
		AdminGroups:     []string{"admins"},
		SetupToken:      testSetupToken,
		LocalLogin:      true,
		SessionLifetime: time.Hour,
	}
	service, err := New(t.Context(), cfg, store)
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodPost, "/setup", nil)
	response := httptest.NewRecorder()
	require.NoError(t, service.SetupLocal(response, request, testSetupToken, "owner", "correct-password"))
	assert.Empty(t, response.Result().Cookies())

	request.RemoteAddr = "127.0.0.1:1234"
	request.Header.Set("X-Forwarded-User", "external-owner")
	request.Header.Set("X-Forwarded-Groups", "admins")
	_, err = service.Authenticate(request)
	require.ErrorIs(t, err, appkitauth.ErrForbidden)

	login := httptest.NewRecorder()
	require.NoError(t, service.SignInLocal(login, httptest.NewRequest(http.MethodPost, "/auth/local", nil), "owner", "correct-password"))
	recoveryRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	require.Len(t, login.Result().Cookies(), 1)
	recoveryRequest.AddCookie(login.Result().Cookies()[0])
	owner, err := service.Authenticate(recoveryRequest)
	require.NoError(t, err)
	assert.True(t, owner.Local)
	require.NoError(t, service.Accounts.UpdateIdentity(t.Context(), owner, "owner", "external-owner", true))

	// Existing mappings remain usable after recovery is disabled.
	cfg.LocalLogin = false
	cfg.SetupToken = ""
	service, err = New(t.Context(), cfg, store)
	require.NoError(t, err)
	actor, err := service.Authenticate(request)
	require.NoError(t, err)
	assert.Equal(t, "owner", actor.Name)
	require.ErrorIs(t, service.Accounts.CreateLocalUser(t.Context(), actor, "second", "correct-password"), appkitauth.ErrForbidden)
	require.ErrorIs(t, service.Accounts.UpdateIdentity(t.Context(), actor, "second", "external-second", true), accounts.ErrAccountUnavailable)

	request.Header.Set("X-Forwarded-User", "external-second")
	_, err = service.Authenticate(request)

	require.ErrorIs(t, err, appkitauth.ErrForbidden)

	pending, err := service.Accounts.PendingIdentities(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"external-second"}, pending)
	require.NoError(t, service.Accounts.ApproveExternalAccount(t.Context(), actor, "second", "external-second"))

	pending, err = service.Accounts.PendingIdentities(t.Context())
	require.NoError(t, err)
	assert.Empty(t, pending)

	second, err := service.Authenticate(request)
	require.NoError(t, err)
	assert.Equal(t, "second", second.Name)
	require.NoError(t, service.Accounts.SetLocalAccess(t.Context(), actor, "second", false))

	_, err = service.Authenticate(request)

	require.ErrorIs(t, err, appkitauth.ErrForbidden)
}

func TestRecoveryDuringOIDCOutage(t *testing.T) {
	t.Parallel()

	cfg := localConfig()
	store := authStore(t)
	localService, err := New(t.Context(), cfg, store)
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodPost, "/auth/local", nil)
	require.NoError(t, localService.SetupLocal(httptest.NewRecorder(), request, testSetupToken, "owner", "correct-password"))

	mode := appkitauth.ModeOIDC
	cfg.Mode = mode
	cfg.LocalLogin = true
	cfg.OIDC.Issuer = "http://127.0.0.1:1"
	cfg.OIDC.GroupClaim = "groups"
	cfg.AdminGroups = []string{"warden-admins"}
	service, err := New(t.Context(), cfg, store)
	require.NoError(t, err)

	response := httptest.NewRecorder()
	require.NoError(t, service.SignInLocal(response, request, "owner", "correct-password"))

	request.AddCookie(response.Result().Cookies()[0])
	user, err := service.Authenticate(request)
	require.NoError(t, err)
	assert.True(t, user.Local)

	_, err = service.resolveExternal(t.Context(), appkitauth.ExternalIdentity{
		Issuer:   cfg.OIDC.Issuer,
		Subject:  "provider-subject",
		Username: "provider-user",
	})

	require.ErrorIs(t, err, appkitauth.ErrForbidden)
	require.NoError(t, service.Accounts.UpdateIdentity(t.Context(), user, "owner", "provider-subject", true))

	links, err := service.Accounts.IdentityLinks(t.Context())
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, cfg.OIDC.Issuer, links[0].Issuer)

	service.recovery = false
	_, err = service.Authenticate(request)

	require.ErrorIs(t, err, appkitauth.ErrUnauthenticated)
}

func TestTrustedProxyWithoutGroupRequirement(t *testing.T) {
	t.Parallel()

	t.Run("requires an approved identity even when groups are optional", func(t *testing.T) {
		t.Parallel()

		store := authStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "local-admin", "hash"))
		linkTestIdentity(t, store, accounts.IdentityLink{
			Username: "local-admin",
			Issuer:   proxyIssuer,
			Subject:  "operator",
		})
		cfg := testProxyConfig()
		cfg.GroupHeaders = nil
		service, err := New(t.Context(), Config{
			Logger: testLogger(),
			Mode:   appkitauth.ModeProxy,
			Proxy:  cfg,
		}, store)
		require.NoError(t, err)

		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("X-Forwarded-User", "operator")

		user, err := service.Authenticate(request)
		require.NoError(t, err)
		assert.Equal(t, "local-admin", user.Name)

		request.Header.Set("X-Forwarded-User", "unapproved")
		_, err = service.Authenticate(request)
		require.ErrorIs(t, err, appkitauth.ErrForbidden)

		request.Header.Set("X-Forwarded-User", "operator")
		request.RemoteAddr = "198.51.100.10:12345"
		_, err = service.Authenticate(request)
		require.ErrorIs(t, err, appkitauth.ErrUnauthenticated)
	})
}

// testProxyConfig supplies resolved framework headers and an explicit loopback trust boundary.
func testProxyConfig() proxy.Config {
	cfg := proxy.Defaults()
	cfg.TrustedCIDRs = []string{"127.0.0.1/32"}

	return cfg
}

// TestAuthenticateProxyDiagnostics verifies that logs explain denial without exposing identity values.
func TestAuthenticateProxyDiagnostics(t *testing.T) {
	t.Parallel()

	t.Run("untrusted peer", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		service := proxyService(t, logger)
		trust := service.proxy.Trust
		calls := 0
		service.proxy.Trust = func(r *http.Request) bool {
			calls++
			return trust(r)
		}
		request := httptest.NewRequest(http.MethodGet, "/?secret=private-query", nil)
		request.RemoteAddr = "198.51.100.10:12345"
		request.Header.Set("Authorization", "Bearer private-token")
		request.Header.Set("Cookie", "private-cookie=secret")
		request.Header.Set("X-Forwarded-User", "private-subject")
		request.Header.Set("X-Forwarded-Groups", "private-group")

		_, err := service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrUnauthenticated)
		require.ErrorIs(t, err, proxy.ErrUntrustedProxy)
		assert.Equal(t, 1, calls)
		assert.Contains(t, logs.String(), `"level":"DEBUG"`)
		assert.Contains(t, logs.String(), `"auth_mode":"proxy"`)
		assert.Contains(t, logs.String(), `"event":"proxy_authentication_rejected"`)
		assert.Contains(t, logs.String(), `"reason":"untrusted_proxy"`)
		assert.NotContains(t, logs.String(), "private-subject")
		assert.NotContains(t, logs.String(), "private-group")
		assert.NotContains(t, logs.String(), "private-token")
		assert.NotContains(t, logs.String(), "private-cookie")
		assert.NotContains(t, logs.String(), "private-query")
	})

	t.Run("missing identity headers", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		service := proxyService(t, logger)
		request := httptest.NewRequest(http.MethodGet, "/?secret=private-query", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("Authorization", "Bearer private-token")
		request.Header.Set("Cookie", "private-cookie=secret")
		request.Header.Set("X-Forwarded-Groups", "private-group")

		_, err := service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrUnauthenticated)
		require.ErrorIs(t, err, proxy.ErrMissingIdentity)
		assert.Contains(t, logs.String(), `"level":"DEBUG"`)
		assert.Contains(t, logs.String(), `"auth_mode":"proxy"`)
		assert.Contains(t, logs.String(), `"event":"proxy_authentication_rejected"`)
		assert.Contains(t, logs.String(), `"reason":"missing_identity_headers"`)
		assert.NotContains(t, logs.String(), "private-subject")
		assert.NotContains(t, logs.String(), "private-group")
		assert.NotContains(t, logs.String(), "private-token")
		assert.NotContains(t, logs.String(), "private-cookie")
		assert.NotContains(t, logs.String(), "private-query")
	})

	t.Run("missing groups", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		service := proxyService(t, logger)
		request := httptest.NewRequest(http.MethodGet, "/?secret=private-query", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("Authorization", "Bearer private-token")
		request.Header.Set("Cookie", "private-cookie=secret")
		request.Header.Set("X-Forwarded-User", "private-subject")

		_, err := service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrForbidden)
		assert.Contains(t, logs.String(), `"level":"DEBUG"`)
		assert.Contains(t, logs.String(), `"auth_mode":"proxy"`)
		assert.Contains(t, logs.String(), `"event":"external_authorization_rejected"`)
		assert.Contains(t, logs.String(), `"reason":"missing_groups"`)
		assert.NotContains(t, logs.String(), "private-subject")
		assert.NotContains(t, logs.String(), "private-group")
		assert.NotContains(t, logs.String(), "private-token")
		assert.NotContains(t, logs.String(), "private-cookie")
		assert.NotContains(t, logs.String(), "private-query")
		assert.Contains(t, logs.String(), `"required_groups":["warden-admins","platform-admins"]`)
		assert.Contains(t, logs.String(), `"received_group_count":0`)
		pending, err := service.Accounts.PendingIdentities(t.Context())
		require.NoError(t, err)
		assert.Empty(t, pending)
	})

	t.Run("nonmatching groups", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		service := proxyService(t, logger)
		request := httptest.NewRequest(http.MethodGet, "/?secret=private-query", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("Authorization", "Bearer private-token")
		request.Header.Set("Cookie", "private-cookie=secret")
		request.Header.Set("X-Forwarded-User", "private-subject")
		request.Header.Set("X-Forwarded-Groups", "private-group")

		_, err := service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrForbidden)
		assert.Contains(t, logs.String(), `"level":"DEBUG"`)
		assert.Contains(t, logs.String(), `"auth_mode":"proxy"`)
		assert.Contains(t, logs.String(), `"event":"external_authorization_rejected"`)
		assert.Contains(t, logs.String(), `"reason":"group_mismatch"`)
		assert.NotContains(t, logs.String(), "private-subject")
		assert.NotContains(t, logs.String(), "private-group")
		assert.NotContains(t, logs.String(), "private-token")
		assert.NotContains(t, logs.String(), "private-cookie")
		assert.NotContains(t, logs.String(), "private-query")
		assert.Contains(t, logs.String(), `"required_groups":["warden-admins","platform-admins"]`)
		assert.Contains(t, logs.String(), `"received_group_count":1`)
		pending, err := service.Accounts.PendingIdentities(t.Context())
		require.NoError(t, err)
		assert.Empty(t, pending)
	})

	t.Run("missing administrator mapping", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		service := proxyService(t, logger)
		request := httptest.NewRequest(http.MethodGet, "/?secret=private-query", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("Authorization", "Bearer private-token")
		request.Header.Set("Cookie", "private-cookie=secret")
		request.Header.Set("X-Forwarded-User", "private-subject")
		request.Header.Set("X-Forwarded-Groups", "warden-admins")

		_, err := service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrForbidden)
		assert.Contains(t, logs.String(), `"level":"DEBUG"`)
		assert.Contains(t, logs.String(), `"auth_mode":"proxy"`)
		assert.Contains(t, logs.String(), `"event":"external_authorization_rejected"`)
		assert.Contains(t, logs.String(), `"reason":"no_enabled_account_mapping"`)
		assert.NotContains(t, logs.String(), "private-subject")
		assert.NotContains(t, logs.String(), "private-group")
		assert.NotContains(t, logs.String(), "private-token")
		assert.NotContains(t, logs.String(), "private-cookie")
		assert.NotContains(t, logs.String(), "private-query")
	})

	t.Run("debug disabled suppresses expected rejection", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, nil))
		service := proxyService(t, logger)
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("X-Forwarded-User", "operator")
		request.Header.Set("X-Forwarded-Groups", "other")

		_, err := service.Authenticate(request)

		require.ErrorIs(t, err, appkitauth.ErrForbidden)
		assert.Empty(t, logs.String())
	})

	t.Run("successful authentication does not log a rejection", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		service := proxyService(t, logger)
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("X-Forwarded-User", "operator")
		request.Header.Set("X-Forwarded-Groups", "warden-admins")

		user, err := service.Authenticate(request)

		require.NoError(t, err)
		assert.Equal(t, "local-admin", user.Name)
		assert.Empty(t, logs.String())
	})
}

func TestProxyStableSubjectAndProfile(t *testing.T) {
	t.Parallel()
	service := proxyService(t, testLogger())
	service.proxy.SubjectHeaders = []string{"X-Auth-Request-Subject"}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "127.0.0.1:12345"
	request.Header.Set("X-Auth-Request-User", "changed-username")
	request.Header.Set("X-Forwarded-Groups", "platform-admins")
	request.Header.Set("X-Auth-Request-Email", "operator@example.test")
	request.Header.Set("X-Auth-Request-Name", "Original Name")
	_, err := service.Authenticate(request)
	require.ErrorIs(t, err, proxy.ErrMissingSubject)
	request.Header.Set("X-Auth-Request-Subject", "operator")
	user, err := service.Authenticate(request)
	require.NoError(t, err)
	assert.Equal(t, "local-admin", user.Name)
	assert.Equal(t, "operator@example.test", user.Profile.Email)
	assert.Equal(t, "Original Name", user.Profile.Label(user.Name))
	require.NoError(t, service.Accounts.UpdateDisplayName(t.Context(), user, "  My Name  "))
	request.Header.Set("X-Auth-Request-Name", "New Provider Name")
	user, err = service.Authenticate(request)
	require.NoError(t, err)
	assert.Equal(t, "New Provider Name", user.Profile.DisplayName)
	assert.Equal(t, "My Name", user.Profile.Label(user.Name))
	require.ErrorIs(t, service.Accounts.UpdateDisplayName(t.Context(), user, "bad\x00name"), accounts.ErrInvalidLocalInput)
	require.NoError(t, service.Accounts.UpdateDisplayName(t.Context(), user, ""))
	user, err = service.Authenticate(request)
	require.NoError(t, err)
	assert.Equal(t, "New Provider Name", user.Profile.Label(user.Name))
}
