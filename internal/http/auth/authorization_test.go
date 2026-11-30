package auth

import (
	"bytes"
	"log/slog"
	"testing"

	appkitauth "github.com/containeroo/appkit/auth"
	appkitconfig "github.com/containeroo/appkit/config"
	"github.com/gi8lino/warden-webui/internal/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExternalAuthorization(t *testing.T) {
	t.Parallel()

	t.Run("accepts either administrator group in proxy mode", func(t *testing.T) {
		t.Parallel()

		groups := []string{"warden-admins", "platform-admins"}
		policy, err := newExternalAuthorization(Config{
			Mode:        appkitauth.ModeProxy,
			Proxy:       testProxyConfig(),
			AdminGroups: groups,
		})
		require.NoError(t, err)
		groups[0] = "changed"

		assert.True(t, policy.permits(appkitauth.ExternalIdentity{Groups: []string{"warden-admins"}}))
		assert.True(t, policy.permits(appkitauth.ExternalIdentity{Groups: []string{"platform-admins"}}))
		assert.False(t, policy.permits(appkitauth.ExternalIdentity{Groups: []string{"changed", "warden-admins-extra"}}))
		assert.False(t, policy.permits(appkitauth.ExternalIdentity{}))
	})

	t.Run("applies the same policy in OIDC mode", func(t *testing.T) {
		t.Parallel()

		policy, err := newExternalAuthorization(Config{
			Mode:        appkitauth.ModeOIDC,
			OIDC:        appkitconfig.OIDC{GroupClaim: "groups"},
			AdminGroups: []string{"warden-admins", "platform-admins"},
		})
		require.NoError(t, err)
		assert.True(t, policy.permits(appkitauth.ExternalIdentity{Groups: []string{"platform-admins"}}))
		assert.False(t, policy.permits(appkitauth.ExternalIdentity{}))
	})

	t.Run("requires an explicit external group policy", func(t *testing.T) {
		t.Parallel()

		_, err := newExternalAuthorization(Config{Mode: appkitauth.ModeOIDC})

		require.ErrorContains(t, err, "requires admin-groups")
	})

	t.Run("rejects blank configured groups", func(t *testing.T) {
		t.Parallel()

		_, err := newExternalAuthorization(Config{
			Mode:        appkitauth.ModeProxy,
			AdminGroups: []string{"admins", " "},
		})

		require.ErrorContains(t, err, "blank groups")
	})

	t.Run("rejects simultaneous group restrictions and opt in", func(t *testing.T) {
		t.Parallel()

		_, err := newExternalAuthorization(Config{
			Mode:                  appkitauth.ModeOIDC,
			AdminGroups:           []string{"admins"},
			AllowAnyExternalGroup: true,
		})

		require.ErrorContains(t, err, "mutually exclusive")
	})

	t.Run("rejects missing group headers with restricted proxy access", func(t *testing.T) {
		t.Parallel()

		_, err := newExternalAuthorization(Config{
			Mode:        appkitauth.ModeProxy,
			AdminGroups: []string{"admins"},
		})

		require.ErrorContains(t, err, "trusted-group-headers")
	})

	t.Run("rejects missing group claim with restricted OIDC access", func(t *testing.T) {
		t.Parallel()

		_, err := newExternalAuthorization(Config{
			Mode:        appkitauth.ModeOIDC,
			AdminGroups: []string{"admins"},
		})

		require.ErrorContains(t, err, "oidc-group-claim")
	})

	t.Run("explicit opt in permits identities without groups", func(t *testing.T) {
		t.Parallel()

		policy, err := newExternalAuthorization(Config{
			Mode:                  appkitauth.ModeProxy,
			AllowAnyExternalGroup: true,
		})
		require.NoError(t, err)
		assert.True(t, policy.permits(appkitauth.ExternalIdentity{}))
	})

	t.Run("local login does not need external policy", func(t *testing.T) {
		t.Parallel()

		policy, err := newExternalAuthorization(Config{Mode: appkitauth.ModeLocal})
		require.NoError(t, err)
		assert.False(t, policy.permits(appkitauth.ExternalIdentity{}))
	})
}

func TestAuthorizeExternalDiagnostics(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	cfg := localConfig()
	cfg.Logger = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cfg.Mode = appkitauth.ModeOIDC
	cfg.LocalLogin = true
	cfg.OIDC.Issuer = "https://provider.example"
	cfg.OIDC.GroupClaim = "groups"
	cfg.AdminGroups = []string{"admins"}
	service, err := New(t.Context(), cfg, authStore(t))
	require.NoError(t, err)

	_, err = service.authorizeExternal(t.Context(), appkitauth.ExternalIdentity{
		Issuer:  cfg.OIDC.Issuer,
		Subject: "private-subject",
		Groups:  []string{"private-group"},
	})

	require.ErrorIs(t, err, appkitauth.ErrForbidden)
	assert.Contains(t, logs.String(), `"auth_mode":"oidc"`)
	assert.Contains(t, logs.String(), `"reason":"group_mismatch"`)
	assert.NotContains(t, logs.String(), "private-subject")
	assert.NotContains(t, logs.String(), "private-group")
}

func TestExternalRegistration(t *testing.T) {
	t.Parallel()

	t.Run("registration without an administrator group is rejected", func(t *testing.T) {
		t.Parallel()

		_, err := newExternalAuthorization(Config{
			Mode:                  appkitauth.ModeProxy,
			AllowAnyExternalGroup: true,
			AllowUserRegistration: true,
		})

		require.ErrorContains(t, err, "allow-user-registration requires admin-groups")
	})

	t.Run("eligible external identity is provisioned without a password", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.Mode = appkitauth.ModeOIDC
		cfg.LocalLogin = true
		cfg.AllowUserRegistration = true
		cfg.AdminGroups = []string{"admins"}
		cfg.OIDC.Issuer = "https://provider.example"
		cfg.OIDC.GroupClaim = "groups"
		store := authStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "founder", "hash"))
		service, err := New(t.Context(), cfg, store)
		require.NoError(t, err)

		identity := appkitauth.ExternalIdentity{
			Issuer:   cfg.OIDC.Issuer,
			Subject:  "stable-subject",
			Username: "alice",
			Groups:   []string{"admins"},
		}
		user, err := service.authorizeExternal(t.Context(), identity)
		require.NoError(t, err)
		assert.Equal(t, "alice", user.Name)
		assert.False(t, user.Local)
		_, err = store.LookupCredential(t.Context(), user.Name)
		require.ErrorIs(t, err, sqlite.ErrNotFound)
	})

	t.Run("ineligible external identity cannot register or request approval", func(t *testing.T) {
		t.Parallel()

		cfg := localConfig()
		cfg.Mode = appkitauth.ModeProxy
		cfg.Proxy = testProxyConfig()
		cfg.AllowUserRegistration = true
		cfg.AdminGroups = []string{"admins"}
		store := authStore(t)
		require.NoError(t, store.CreateInitialAdministrator(t.Context(), "founder", "hash"))
		service, err := New(t.Context(), cfg, store)
		require.NoError(t, err)

		_, err = service.authorizeExternal(t.Context(), appkitauth.ExternalIdentity{
			Issuer:   proxyIssuer,
			Subject:  "subject",
			Username: "alice",
			Groups:   []string{"readers"},
		})
		require.ErrorIs(t, err, appkitauth.ErrForbidden)
		users, err := store.LocalUsers(t.Context())
		require.NoError(t, err)
		assert.Len(t, users, 1)
		pending, err := service.PendingIdentities(t.Context())
		require.NoError(t, err)
		assert.Empty(t, pending)
	})
}
