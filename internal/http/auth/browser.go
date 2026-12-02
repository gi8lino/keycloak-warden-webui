package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/oidc"
	"github.com/gi8lino/warden-webui/internal/accounts"
)

// New configures Appkit adapters around the application's durable credential and session store.
func New(ctx context.Context, cfg Config, repository Repository) (*Service, error) {
	if repository == nil {
		return nil, errors.New("authentication repository is required")
	}

	authorization, err := newExternalAuthorization(cfg)
	if err != nil {
		return nil, err
	}

	logger := cfg.Logger

	manager, cookies := newSessions(repository, cfg.SessionLifetime, cfg.PublicURL, cfg.RoutePrefix)
	service := &Service{
		logger:        logger.With("component", "authentication", "auth_mode", cfg.Mode),
		mode:          cfg.Mode,
		recovery:      cfg.LocalLogin,
		local:         newLocal(repository, manager),
		routePrefix:   cfg.RoutePrefix,
		authorization: authorization,
		registration:  cfg.AllowUserRegistration,
		repository:    repository,
		setupDigest:   sha256.Sum256([]byte(cfg.SetupToken)),
		sessions:      manager,
		cookies:       cookies,
	}

	switch service.mode {
	case appkitauth.ModeLocal:
		// Local credentials are also used by optional recovery login.

	case appkitauth.ModeOIDC:
		service.discoverOIDC = func(ctx context.Context) (*oidc.Flow, error) {
			return newOIDC(ctx, cfg.OIDC, cfg.PublicURL, cfg.RoutePrefix)
		}
		if !service.recovery {
			if _, err := service.oidcFlow(ctx); err != nil {
				return nil, err
			}
		}

		service.issuer = cfg.OIDC.Issuer

	case appkitauth.ModeProxy:
		authenticator, err := newTrustedProxy(cfg.Proxy, service.authorizeExternal)
		if err != nil {
			return nil, err
		}

		service.proxy = authenticator
		service.issuer = proxyIssuer

	case appkitauth.ModeNone:
		return nil, errors.New("unauthenticated mode is not supported")

	default:
		return nil, fmt.Errorf("unsupported authentication mode: %s", service.mode)
	}

	service.Accounts = accounts.New(repository, service.LocalLoginEnabled(), service.issuer)

	required, err := repository.SetupRequired(ctx)
	if err != nil {
		return nil, fmt.Errorf("check initial administrator: %w", err)
	}

	service.setupRequired.Store(required)

	if required && len(cfg.SetupToken) < 32 {
		return nil, errors.New("setup-token must be at least 32 characters until the initial administrator is created")
	}

	if required && service.needsSetupAccess() {
		return nil, errors.New("initial external setup requires --local-login or --allow-user-registration")
	}

	if service.RegistrationEnabled() && len(service.authorization.groups) == 0 {
		service.logger.WarnContext(ctx, "automatic administrator registration enabled without group restrictions",
			"event", "unrestricted_external_registration",
		)
	}

	return service, nil
}

// needsSetupAccess identifies deployments without a path to administrator access after setup.
func (s *Service) needsSetupAccess() bool {
	return s.mode != appkitauth.ModeLocal && !s.recovery && !s.registration
}
