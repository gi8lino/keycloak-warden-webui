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
	LookupCredential(context.Context, string) (string, error)
	ChangePassword(context.Context, string, string, string) error
	LocalUsers(context.Context) ([]LocalUser, error)
	CreateLocalUser(context.Context, string, string) error
	SetLocalAccess(context.Context, string, string, bool) error
	ApproveExternalAccount(context.Context, IdentityLink) error
	IdentityLinks(context.Context, string) ([]IdentityLink, error)
	PendingIdentities(context.Context, string) ([]string, error)
	ApproveIdentity(context.Context, IdentityLink) error
	UnlinkIdentity(context.Context, IdentityLink) error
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
	return &Service{repository: repository, localLogin: localLogin, issuer: issuer}
}
