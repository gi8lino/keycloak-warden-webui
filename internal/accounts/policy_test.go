package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateCredentials(t *testing.T) {
	t.Parallel()

	t.Run("accepts both password length boundaries", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, ValidateCredentials(strings.Repeat("u", maxUsernameLength), strings.Repeat("p", minPasswordLength)))
		require.NoError(t, ValidateCredentials("operator", strings.Repeat("p", maxPasswordLength)))
	})

	t.Run("rejects passwords above bcrypt byte limit", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, ValidateCredentials("operator", strings.Repeat("ä", maxPasswordLength/2)))
		require.ErrorIs(t, ValidateCredentials("operator", strings.Repeat("ä", maxPasswordLength/2+1)), ErrInvalidLocalInput)
	})

	t.Run("rejects short and whitespace-only passwords", func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, ValidateCredentials("operator", strings.Repeat("p", minPasswordLength-1)), ErrInvalidLocalInput)
		require.ErrorIs(t, ValidateCredentials("operator", strings.Repeat(" ", minPasswordLength)), ErrInvalidLocalInput)
	})

	t.Run("rejects unsafe and oversized usernames", func(t *testing.T) {
		t.Parallel()

		assert.False(t, ValidUsername(" \t "))
		assert.False(t, ValidUsername("admin\x00other"))
		assert.False(t, ValidUsername("admin\nother"))
		assert.False(t, ValidUsername("admin\rother"))
		assert.False(t, ValidUsername("admin\tother"))
		assert.False(t, ValidUsername(strings.Repeat("u", maxUsernameLength+1)))
	})
}

func TestProfileLabel(t *testing.T) {
	t.Parallel()

	t.Run("prefers the account owner's override", func(t *testing.T) {
		t.Parallel()

		profile := Profile{
			Email:               "provider@example.com",
			DisplayName:         "Provider name",
			DisplayNameOverride: "Preferred name",
		}

		assert.Equal(t, "Preferred name", profile.Label("operator"))
		profile.DisplayNameOverride = ""
		assert.Equal(t, "Provider name", profile.Label("operator"))
		profile.DisplayName = ""
		assert.Equal(t, "operator", profile.Label("operator"))
		assert.Equal(t, "provider@example.com", profile.Label(""))
	})
}

func TestValidDisplayName(t *testing.T) {
	t.Parallel()

	t.Run("counts Unicode code points instead of bytes", func(t *testing.T) {
		t.Parallel()

		assert.True(t, ValidDisplayName(strings.Repeat("界", MaxDisplayNameLength)))
		assert.False(t, ValidDisplayName(strings.Repeat("界", MaxDisplayNameLength+1)))
	})

	t.Run("allows clearing the preference but rejects malformed text", func(t *testing.T) {
		t.Parallel()

		assert.True(t, ValidDisplayName(""))
		assert.False(t, ValidDisplayName("Alice\nBob"))
		assert.False(t, ValidDisplayName("Alice\x7f"))
		assert.False(t, ValidDisplayName("\xff"))
	})
}

// profileRepository records profile mutations while exposing no other repository operations.
type profileRepository struct {
	// Repository supplies the unused persistence contract.
	Repository
	// username identifies the account whose preference was written.
	username string
	// link identifies the verified provider mapping supplied for synchronization.
	link IdentityLink
	// email holds the sanitized provider email.
	email string
	// name holds the sanitized display name.
	name string
	// err is the optional persistence failure.
	err error
}

// SaveDisplayNameOverride records the requested account preference.
func (r *profileRepository) SaveDisplayNameOverride(_ context.Context, username, name string) error {
	r.username = username
	r.name = name
	return r.err
}

// SyncExternalProfile records the provider identity and sanitized attributes.
func (r *profileRepository) SyncExternalProfile(_ context.Context, link IdentityLink, email, name string) error {
	r.link = link
	r.email = email
	r.name = name
	return r.err
}

func TestProfileMutations(t *testing.T) {
	t.Parallel()

	t.Run("trims a display name and permits reset", func(t *testing.T) {
		t.Parallel()

		repository := &profileRepository{}
		service := New(repository, false, "issuer")
		actor := User{Name: "operator"}

		require.NoError(t, service.UpdateDisplayName(t.Context(), actor, "  Preferred name  "))
		assert.Equal(t, "operator", repository.username)
		assert.Equal(t, "Preferred name", repository.name)
		require.NoError(t, service.UpdateDisplayName(t.Context(), actor, "   "))
		assert.Empty(t, repository.name)
	})

	t.Run("rejects unauthenticated and invalid updates before persistence", func(t *testing.T) {
		t.Parallel()

		service := New(nil, false, "issuer")
		require.ErrorIs(t, service.UpdateDisplayName(t.Context(), User{}, "Name"), ErrInvalidLocalInput)
		require.ErrorIs(t, service.UpdateDisplayName(t.Context(), User{Name: "operator"}, "bad\nname"), ErrInvalidLocalInput)
	})

	t.Run("translates an unavailable account and preserves other failures", func(t *testing.T) {
		t.Parallel()

		repository := &profileRepository{err: ErrNotFound}
		service := New(repository, false, "issuer")
		actor := User{Name: "operator"}

		require.ErrorIs(t, service.UpdateDisplayName(t.Context(), actor, "Name"), ErrAccountUnavailable)
		failure := errors.New("storage unavailable")
		repository.err = failure
		require.ErrorIs(t, service.UpdateDisplayName(t.Context(), actor, "Name"), failure)
	})

	t.Run("sanitizes provider metadata without changing identity", func(t *testing.T) {
		t.Parallel()

		repository := &profileRepository{}
		service := New(repository, false, "issuer")
		actor := User{
			Name:    "operator",
			Issuer:  "issuer",
			Subject: "subject",
		}

		require.NoError(t, service.SyncExternalProfile(t.Context(), actor, "  user@example.com  ", "  Provider name  "))
		assert.Equal(t, IdentityLink{
			Username: "operator",
			Issuer:   "issuer",
			Subject:  "subject",
		}, repository.link)
		assert.Equal(t, "user@example.com", repository.email)
		assert.Equal(t, "Provider name", repository.name)

		require.NoError(t, service.SyncExternalProfile(t.Context(), actor, "bad\nemail", "bad\nname"))
		assert.Empty(t, repository.email)
		assert.Empty(t, repository.name)
	})
}

func TestLocalAccountAuthorization(t *testing.T) {
	t.Parallel()

	t.Run("forbids unauthenticated account management before persistence", func(t *testing.T) {
		t.Parallel()

		service := New(nil, true, "")
		_, err := service.LocalUsers(t.Context(), User{})
		require.ErrorIs(t, err, appkitauth.ErrForbidden)
		require.ErrorIs(t, service.CreateLocalUser(t.Context(), User{}, "other", "valid-password"), appkitauth.ErrForbidden)
		require.ErrorIs(t, service.SetLocalAccess(t.Context(), User{}, "other", false), appkitauth.ErrForbidden)
	})

	t.Run("forbids local password changes for external sessions", func(t *testing.T) {
		t.Parallel()

		service := New(nil, true, "issuer")
		require.ErrorIs(t, service.ChangeLocalPassword(t.Context(), User{Name: "operator"}, "old-password", "new-password"), appkitauth.ErrForbidden)
	})

	t.Run("forbids local credentials when local login is disabled", func(t *testing.T) {
		t.Parallel()

		service := New(nil, false, "issuer")
		actor := User{
			Name:  "operator",
			Local: true,
		}

		require.ErrorIs(t, service.CreateLocalUser(t.Context(), actor, "other", "valid-password"), appkitauth.ErrForbidden)
		require.ErrorIs(t, service.ChangeLocalPassword(t.Context(), actor, "old-password", "new-password"), appkitauth.ErrForbidden)
	})
}
