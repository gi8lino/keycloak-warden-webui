package auth

import (
	"context"
	"errors"
	"strings"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/groups"
)

// externalAuthorization defines the application-owned group gate for external login.
type externalAuthorization struct {
	// groups lists eligible administrator groups.
	groups []string
	// allowAnyGroup explicitly permits external identities without group membership.
	allowAnyGroup bool
}

// newExternalAuthorization validates and copies the external authorization policy.
func newExternalAuthorization(cfg Config) (externalAuthorization, error) {
	if cfg.Mode != appkitauth.ModeOIDC && cfg.Mode != appkitauth.ModeProxy {
		return externalAuthorization{}, nil
	}

	policy := externalAuthorization{allowAnyGroup: cfg.AllowAnyExternalGroup}
	for _, group := range cfg.AdminGroups {
		group = strings.TrimSpace(group)
		if group == "" {
			return externalAuthorization{}, errors.New("admin-groups must not contain blank groups")
		}
		policy.groups = append(policy.groups, group)
	}

	if policy.allowAnyGroup {
		if len(policy.groups) != 0 {
			return externalAuthorization{}, errors.New("admin-groups and allow-any-external-group are mutually exclusive")
		}
		return policy, nil
	}

	if len(policy.groups) == 0 {
		return externalAuthorization{}, errors.New("external authentication requires admin-groups or explicit allow-any-external-group")
	}
	if cfg.Mode == appkitauth.ModeProxy && len(cfg.Proxy.GroupHeaders) == 0 {
		return externalAuthorization{}, errors.New("admin-groups requires trusted-group-headers in proxy mode")
	}
	if cfg.Mode == appkitauth.ModeOIDC && strings.TrimSpace(cfg.OIDC.GroupClaim) == "" {
		return externalAuthorization{}, errors.New("admin-groups requires oidc-group-claim in OIDC mode")
	}

	return policy, nil
}

// permits reports whether a verified external identity passes the group gate.
func (p externalAuthorization) permits(identity appkitauth.ExternalIdentity) bool {
	return p.allowAnyGroup || groups.ContainsAny(identity.Groups, p.groups...)
}

// authorizeExternal checks group membership before resolving an approved local administrator.
func (s *Service) authorizeExternal(ctx context.Context, identity appkitauth.ExternalIdentity) (User, error) {
	if !s.authorization.permits(identity) {
		reason := "group_mismatch"
		if len(identity.Groups) == 0 {
			reason = "missing_groups"
		}

		s.logger.DebugContext(ctx, "external authorization rejected",
			"event", "external_authorization_rejected",
			"reason", reason,
			"required_groups", s.authorization.groups,
			"received_group_count", len(identity.Groups),
		)

		return User{}, appkitauth.ErrForbidden
	}

	user, err := s.resolveExternal(ctx, identity.Issuer, identity.Subject)
	if s.mode == appkitauth.ModeOIDC && err != nil && !errors.Is(err, appkitauth.ErrForbidden) {
		s.logger.ErrorContext(ctx, "external account resolution failed",
			"event", "external_authorization_failed",
			"reason", "account_resolution_failed",
		)
	}

	return user, err
}
