package accounts

import "context"

// Repository is the persistence contract required by account administration.
type Repository interface {
	// AccountProfile loads the current profile of an enabled account.
	AccountProfile(context.Context, string) (Profile, error)
	// SyncExternalProfile records provider metadata for an existing identity link.
	SyncExternalProfile(context.Context, IdentityLink, string, string) error
	// SaveDisplayNameOverride updates only the account presentation preference.
	SaveDisplayNameOverride(context.Context, string, string) error
	// LookupCredential reads the password hash for an enabled local account.
	LookupCredential(context.Context, string) (string, error)
	// ChangePassword compares and replaces the password hash and revokes local sessions.
	ChangePassword(context.Context, string, string, string) error
	// LocalUsers lists administrator accounts without credential material.
	LocalUsers(context.Context) ([]LocalUser, error)
	// CreateLocalUser creates a local credential and its administrator account atomically.
	CreateLocalUser(context.Context, string, string) error
	// SetLocalAccess updates another account and revokes sessions when disabled.
	SetLocalAccess(context.Context, string, string, bool) error
	// ApproveExternalAccount creates a passwordless account for a verified pending identity.
	ApproveExternalAccount(context.Context, IdentityLink) error
	// IdentityLinks lists mappings for the selected provider.
	IdentityLinks(context.Context, string) ([]IdentityLink, error)
	// PendingIdentities lists verified subjects awaiting approval for the selected provider.
	PendingIdentities(context.Context, string) ([]string, error)
	// ApproveIdentity links a pending subject to an enabled account.
	ApproveIdentity(context.Context, IdentityLink) error
	// UnlinkIdentity revokes the selected mapping and its sessions.
	UnlinkIdentity(context.Context, IdentityLink) error
	// ResolveExternalAccount resolves an identity or provisions an eligible new account.
	ResolveExternalAccount(context.Context, IdentityLink, string, bool) (string, error)
}

// Service applies account policies independently of browser transport and storage.
type Service struct {
	// repository persists directory changes atomically.
	repository Repository
	// localLogin enables password management for this deployment.
	localLogin bool
	// issuer scopes administration to the active external provider.
	issuer string
}

// New configures account administration using the finalized authentication policy.
func New(repository Repository, localLogin bool, issuer string) *Service {
	return &Service{
		repository: repository,
		localLogin: localLogin,
		issuer:     issuer,
	}
}
