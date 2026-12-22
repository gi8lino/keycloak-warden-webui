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

// minSetupTokenBytes applies until the first administrator exists.
const minSetupTokenBytes = 32

// New configures Appkit adapters around the application's durable credential and session store.
func New(ctx context.Context, cfg Config, repository Repository) (*Service, error) {
	if repository == nil {
		return nil, errors.New("authentication repository is required")
	}

	authorization, err := newExternalAuthorization(cfg)
	if err != nil {
		return nil, err
	}

	if cfg.Logger == nil {
		return nil, errors.New("authentication logger is required")
	}

	manager, cookies := newSessions(repository, cfg.SessionLifetime, cfg.PublicURL, cfg.RoutePrefix)
	service := &Service{
		logger:        cfg.Logger.With("component", "authentication", "auth_mode", cfg.Mode),
		mode:          cfg.Mode,
		recovery:      cfg.LocalLogin,
		routePrefix:   cfg.RoutePrefix,
		authorization: authorization,
		registration:  cfg.AllowUserRegistration,
		repository:    repository,
		setupDigest:   sha256.Sum256([]byte(cfg.SetupToken)),
		sessions:      manager,
		cookies:       cookies,
	}

	if err := service.configureMode(ctx, cfg); err != nil {
		return nil, err
	}

	service.Accounts = accounts.New(repository, service.LocalLoginEnabled(), service.issuer)

	if err := service.initializeSetup(ctx, cfg.SetupToken); err != nil {
		return nil, err
	}

	if service.RegistrationEnabled() && len(service.authorization.groups) == 0 {
		service.logger.WarnContext(
			ctx, "automatic administrator registration enabled without group restrictions",
			"event", "unrestricted_external_registration",
		)
	}

	return service, nil
}

// configureMode attaches the selected external provider and preserves optional local recovery.
func (s *Service) configureMode(ctx context.Context, cfg Config) error {
	switch s.mode {
	case appkitauth.ModeLocal:
		// Local credentials are also used by optional recovery login.

	case appkitauth.ModeOIDC:
		s.discoverOIDC = func(ctx context.Context) (*oidc.Flow, error) {
			return newOIDC(ctx, cfg.OIDC, cfg.PublicURL, cfg.RoutePrefix)
		}
		if !s.recovery {
			if _, err := s.oidcFlow(ctx); err != nil {
				return err
			}
		}

		s.issuer = cfg.OIDC.Issuer

	case appkitauth.ModeProxy:
		authenticator, err := newTrustedProxy(cfg.Proxy, s.authorizeExternal)
		if err != nil {
			return err
		}

		s.proxy = authenticator
		s.issuer = proxyIssuer

	case appkitauth.ModeNone:
		return errors.New("unauthenticated mode is not supported")

	default:
		return fmt.Errorf("unsupported authentication mode: %s", s.mode)
	}

	return nil
}

// initializeSetup loads bootstrap state and validates that a fresh installation has an access path.
func (s *Service) initializeSetup(ctx context.Context, setupToken string) error {
	required, err := s.repository.SetupRequired(ctx)
	if err != nil {
		return fmt.Errorf("check initial administrator: %w", err)
	}

	s.setupRequired.Store(required)

	if required && len(setupToken) < minSetupTokenBytes {
		return errors.New("setup-token must be at least 32 bytes until the initial administrator is created")
	}

	if required && s.needsSetupAccess() {
		return errors.New("initial external setup requires --local-login or --allow-user-registration")
	}

	return nil
}

// needsSetupAccess identifies deployments without a path to administrator access after setup.
func (s *Service) needsSetupAccess() bool {
	return s.mode != appkitauth.ModeLocal && !s.recovery && !s.registration
}
