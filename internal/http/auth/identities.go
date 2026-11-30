package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/provisioning"

	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/gi8lino/warden-webui/internal/sqlite"
)

// resolveExternal binds the verified subject to an enabled local administrator.
func (s *Service) resolveExternal(ctx context.Context, identity appkitauth.ExternalIdentity) (User, error) {
	if s.SetupRequired() {
		return User{}, appkitauth.ErrUnauthenticated
	}

	resolver := provisioning.Accounts[User]{
		Resolve:         s.lookupAdministrator,
		IsAdministrator: func(u User) bool { return u.Name != "" },
	}

	return resolver.Login(
		ctx,
		provisioning.AccessPolicy{
			RequireAdministrator: true,
			AllowRegistration:    s.RegistrationEnabled(),
		},
		provisioning.Identity{
			Issuer:   identity.Issuer,
			Subject:  identity.Subject,
			Username: identity.Username,
		})
}

// lookupAdministrator resolves a verified subject without adopting accounts by name.
func (s *Service) lookupAdministrator(ctx context.Context, id provisioning.Identity, registration bool) (User, error) {
	// Preserve opaque identity keys; use the provider username only as a display label.
	fallback := externalUsername(id.Issuer, id.Subject)
	name := strings.TrimSpace(id.Username)
	if !validUsername(name) {
		name = fallback
	}

	name, err := s.repository.ResolveExternalAccount(ctx, accounts.IdentityLink{
		Issuer:   id.Issuer,
		Subject:  id.Subject,
		Username: name,
	}, fallback, registration)
	if errors.Is(err, sqlite.ErrNotFound) {
		s.logger.DebugContext(ctx, "external authorization rejected",
			"event", "external_authorization_rejected",
			"reason", "no_enabled_account_mapping",
		)

		return User{}, appkitauth.ErrForbidden
	}
	if err != nil {
		return User{}, err
	}

	return User{Name: name, Issuer: id.Issuer, Subject: id.Subject}, nil
}

// externalUsername provides a stable alternative for invalid or already-used names.
func externalUsername(issuer, subject string) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%s%s", len(issuer), issuer, subject)))
	return fmt.Sprintf("external-%x", digest[:16])
}

// ApproveExternalAccount creates an administrator without a local password.
func (s *Service) ApproveExternalAccount(ctx context.Context, actor User, name, subject string) error {
	name = strings.TrimSpace(name)
	if !s.canUpdateIdentity(actor, subject) || !validUsername(name) {
		return ErrInvalidLocalInput
	}

	return accountOperationError(s.repository.ApproveExternalAccount(ctx, accounts.IdentityLink{
		Username: name,
		Issuer:   s.issuer,
		Subject:  subject,
	}))
}

// IdentityLinks lists explicit mappings for the authenticated administration page.
func (s *Service) IdentityLinks(ctx context.Context) ([]accounts.IdentityLink, error) {
	if s.issuer == "" {
		return nil, nil
	}

	return s.repository.IdentityLinks(ctx, s.issuer)
}

// PendingIdentities lists verified login attempts awaiting approval for the active issuer.
func (s *Service) PendingIdentities(ctx context.Context) ([]string, error) {
	if s.issuer == "" {
		return nil, nil
	}

	return s.repository.PendingIdentities(ctx, s.issuer)
}

// UpdateIdentity assigns or removes an external login from a local administrator.
func (s *Service) UpdateIdentity(ctx context.Context, actor User, name, subject string, add bool) error {
	if !s.canUpdateIdentity(actor, subject) {
		return ErrInvalidLocalInput
	}

	link := accounts.IdentityLink{Username: name, Issuer: s.issuer, Subject: subject}
	if add {
		return accountOperationError(s.repository.ApproveIdentity(ctx, link))
	}
	if actor.Issuer == s.issuer && actor.Subject == subject {
		return ErrAccountUnavailable
	}

	return accountOperationError(s.repository.UnlinkIdentity(ctx, link))
}

// canUpdateIdentity requires an authenticated account and a provider-scoped subject.
func (s *Service) canUpdateIdentity(actor User, subject string) bool {
	return actor.Name != "" && s.issuer != "" && strings.TrimSpace(subject) != ""
}
