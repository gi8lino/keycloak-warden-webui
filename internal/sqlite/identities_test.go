package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gi8lino/warden-webui/internal/accounts"
)

// TestIdentityOwnership checks issuer isolation, uniqueness and revocation across relinking.
func TestIdentityOwnership(t *testing.T) {
	t.Parallel()

	store := testStore(t)
	link := accounts.IdentityLink{Issuer: "https://identity.example", Subject: "123", Username: "admin"}
	require.NoError(t, store.CreateFounder(t.Context(), "admin", "hash", &link))
	require.ErrorIs(t, store.LinkIdentity(t.Context(), link), ErrIdentityLinked)

	_, err := store.ResolveIdentity(t.Context(), "https://other.example", "123")

	require.ErrorIs(t, err, ErrNotFound)
	require.NoError(t, store.CreateSession(t.Context(), "token", Session{Name: "admin", Issuer: link.Issuer, Subject: link.Subject}, time.Now().Add(time.Hour)))
	require.NoError(t, store.UnlinkIdentity(t.Context(), link))
	require.NoError(t, store.LinkIdentity(t.Context(), link))

	_, err = store.LookupSession(t.Context(), "token")

	require.ErrorIs(t, err, ErrNotFound)
}
