package sqlite

import (
	"testing"
	"time"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/local"
	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountServiceLocalCredentials(t *testing.T) {
	t.Parallel()

	t.Run("creates an administrator with a hashed password and normalized username", func(t *testing.T) {
		t.Parallel()
		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		service := accounts.New(store, true, "issuer")
		actor := accounts.User{Name: "founder"}

		require.NoError(t, service.CreateLocalUser(ctx, actor, " operator ", "initial-password"))
		hash, err := store.LookupCredential(ctx, "operator")
		require.NoError(t, err)
		assert.NotEqual(t, "initial-password", hash)
		require.NoError(t, local.VerifyPassword(hash, "initial-password"))
		require.ErrorIs(t, service.CreateLocalUser(ctx, actor, "operator", "another-password"), accounts.ErrUsernameTaken)
		require.ErrorIs(t, service.CreateLocalUser(ctx, actor, "other", "short"), accounts.ErrInvalidLocalInput)

		users, err := service.LocalUsers(ctx, actor)
		require.NoError(t, err)
		require.Len(t, users, 2)
		assert.Equal(t, "operator", users[1].Username)
		assert.True(t, users[1].HasLocalCredentials)
	})

	t.Run("rejects an incorrect password without revoking an existing session", func(t *testing.T) {
		t.Parallel()
		store := testStore(t)
		ctx := t.Context()
		hash, err := local.HashPassword("initial-password")
		require.NoError(t, err)
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", hash))
		require.NoError(t, store.CreateLocalSession(ctx, "token", "founder", hash, time.Now().Add(time.Hour)))
		service := accounts.New(store, true, "issuer")
		actor := accounts.User{
			Name:  "founder",
			Local: true,
		}

		require.ErrorIs(t, service.ChangeLocalPassword(ctx, actor, "wrong-password", "replacement-password"), appkitauth.ErrInvalidCredentials)
		require.ErrorIs(t, service.ChangeLocalPassword(ctx, actor, "initial-password", "short"), accounts.ErrInvalidLocalInput)
		current, err := store.LookupCredential(ctx, "founder")
		require.NoError(t, err)
		assert.Equal(t, hash, current)
		_, err = store.LookupSession(ctx, "token")
		require.NoError(t, err)
	})

	t.Run("rotates credentials and revokes local sessions", func(t *testing.T) {
		t.Parallel()
		store := testStore(t)
		ctx := t.Context()
		hash, err := local.HashPassword("initial-password")
		require.NoError(t, err)
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", hash))
		require.NoError(t, store.CreateLocalSession(ctx, "token", "founder", hash, time.Now().Add(time.Hour)))
		service := accounts.New(store, true, "issuer")
		actor := accounts.User{
			Name:  "founder",
			Local: true,
		}

		require.NoError(t, service.ChangeLocalPassword(ctx, actor, "initial-password", "replacement-password"))
		current, err := store.LookupCredential(ctx, "founder")
		require.NoError(t, err)
		require.NoError(t, local.VerifyPassword(current, "replacement-password"))
		require.Error(t, local.VerifyPassword(current, "initial-password"))
		_, err = store.LookupSession(ctx, "token")
		require.ErrorIs(t, err, accounts.ErrNotFound)
		require.ErrorIs(t, service.ChangeLocalPassword(ctx, actor, "initial-password", "another-password"), appkitauth.ErrInvalidCredentials)
	})

	t.Run("maps missing credentials and protected accounts to public errors", func(t *testing.T) {
		t.Parallel()
		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		service := accounts.New(store, true, "issuer")
		actor := accounts.User{
			Name:  "missing",
			Local: true,
		}
		require.ErrorIs(t, service.ChangeLocalPassword(ctx, actor, "initial-password", "replacement-password"), appkitauth.ErrInvalidCredentials)
		require.ErrorIs(t, service.SetLocalAccess(ctx, accounts.User{Name: "founder"}, "founder", false), accounts.ErrAccountUnavailable)
	})
}

func TestAccountServiceExternalIdentities(t *testing.T) {
	t.Parallel()

	t.Run("keeps pending identities and links scoped to the configured issuer", func(t *testing.T) {
		t.Parallel()
		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		service := accounts.New(store, true, "issuer")
		other := accounts.New(store, true, "other-issuer")
		actor := accounts.User{Name: "founder"}
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "preferred",
		}
		_, err := service.ResolveExternal(ctx, link, false)
		require.ErrorIs(t, err, accounts.ErrNotFound)
		link.Issuer = "other-issuer"
		_, err = other.ResolveExternal(ctx, link, false)
		require.ErrorIs(t, err, accounts.ErrNotFound)
		pending, err := service.PendingIdentities(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{"subject"}, pending)

		require.NoError(t, service.ApproveExternalAccount(ctx, actor, " approved ", "subject"))
		links, err := service.IdentityLinks(ctx)
		require.NoError(t, err)
		assert.Equal(t, []accounts.IdentityLink{{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "approved",
		}}, links)
		pending, err = service.PendingIdentities(ctx)
		require.NoError(t, err)
		assert.Empty(t, pending)
		pending, err = other.PendingIdentities(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{"subject"}, pending)
		links, err = other.IdentityLinks(ctx)
		require.NoError(t, err)
		assert.Empty(t, links)
		_, err = store.LookupCredential(ctx, "approved")
		require.ErrorIs(t, err, accounts.ErrNotFound)
	})

	t.Run("links pending subjects and refuses self-unlinking", func(t *testing.T) {
		t.Parallel()
		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		require.NoError(t, store.CreateLocalUser(ctx, "operator", "hash"))
		service := accounts.New(store, true, "issuer")
		actor := accounts.User{Name: "founder"}
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "operator",
		}
		_, err := service.ResolveExternal(ctx, link, false)
		require.ErrorIs(t, err, accounts.ErrNotFound)
		require.NoError(t, service.UpdateIdentity(ctx, actor, "operator", "subject", true))
		user, err := service.ResolveExternal(ctx, link, false)
		require.NoError(t, err)
		assert.Equal(t, "operator", user.Name)
		require.ErrorIs(t, service.UpdateIdentity(ctx, user, "operator", "subject", false), accounts.ErrAccountUnavailable)
		require.NoError(t, service.UpdateIdentity(ctx, actor, "operator", "subject", false))
		_, err = service.ResolveExternal(ctx, link, true)
		require.ErrorIs(t, err, accounts.ErrNotFound)
		pending, err := service.PendingIdentities(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{"subject"}, pending)
	})

	t.Run("uses a stable fallback for invalid or occupied provider usernames", func(t *testing.T) {
		t.Parallel()
		store := testStore(t)
		ctx := t.Context()
		require.NoError(t, store.CreateInitialAdministrator(ctx, "founder", "hash"))
		service := accounts.New(store, true, "issuer")
		link := accounts.IdentityLink{
			Issuer:   "issuer",
			Subject:  "subject",
			Username: "founder",
		}
		first, err := service.ResolveExternal(ctx, link, true)
		require.NoError(t, err)
		assert.NotEqual(t, "founder", first.Name)
		assert.True(t, accounts.ValidUsername(first.Name))
		assert.Equal(t, "issuer", first.Issuer)
		assert.Equal(t, "subject", first.Subject)
		link.Username = "invalid\nname"
		again, err := service.ResolveExternal(ctx, link, true)
		require.NoError(t, err)
		assert.Equal(t, first, again)
		link.Subject = "different-subject"
		second, err := service.ResolveExternal(ctx, link, true)
		require.NoError(t, err)
		assert.NotEqual(t, first.Name, second.Name)
		assert.True(t, accounts.ValidUsername(second.Name))
	})

	t.Run("rejects identity administration without an authenticated actor or issuer", func(t *testing.T) {
		t.Parallel()
		service := accounts.New(nil, true, "issuer")
		require.ErrorIs(t, service.ApproveExternalAccount(t.Context(), accounts.User{}, "operator", "subject"), accounts.ErrInvalidLocalInput)
		require.ErrorIs(t, service.UpdateIdentity(t.Context(), accounts.User{Name: "founder"}, "operator", " ", true), accounts.ErrInvalidLocalInput)
		localOnly := accounts.New(nil, true, "")
		require.ErrorIs(t, localOnly.UpdateIdentity(t.Context(), accounts.User{Name: "founder"}, "operator", "subject", true), accounts.ErrInvalidLocalInput)
		links, err := localOnly.IdentityLinks(t.Context())
		require.NoError(t, err)
		assert.Empty(t, links)
		pending, err := localOnly.PendingIdentities(t.Context())
		require.NoError(t, err)
		assert.Empty(t, pending)
	})
}
