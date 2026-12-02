package sqlite

import (
	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/stretchr/testify/require"
	"testing"
)

// linkTestIdentity exercises pending sign-in and explicit approval to establish an account mapping.
func linkTestIdentity(t *testing.T, store *Store, link accounts.IdentityLink) {
	t.Helper()
	_, err := store.ResolveExternalAccount(t.Context(), link, "fallback", false)
	require.ErrorIs(t, err, ErrNotFound)
	require.NoError(t, store.ApproveIdentity(t.Context(), link))
}
