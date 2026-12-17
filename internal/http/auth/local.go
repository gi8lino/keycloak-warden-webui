package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/local"
	"github.com/gi8lino/warden-webui/internal/accounts"
)

// SetupLocal atomically provisions the initial administrator and issues a session in local mode.
func (s *Service) SetupLocal(w http.ResponseWriter, r *http.Request, token, username, password string) error {
	if !s.SetupRequired() {
		return accounts.ErrSetupComplete
	}

	username = strings.TrimSpace(username)

	var credentialHash string
	setup := local.Setup[User]{
		TokenDigest: &s.setupDigest, Validate: accounts.ValidateCredentials,
		Create: func(ctx context.Context, name, hash string) (User, error) {
			credentialHash = hash
			return User{
				Name:  name,
				Local: true,
			}, s.repository.CreateInitialAdministrator(ctx, name, hash)
		},
	}
	user, err := setup.Bootstrap(r.Context(), token, username, password)
	if errors.Is(err, accounts.ErrSetupComplete) {
		// Another concurrent setup already committed the initial administrator.
		s.setupRequired.Store(false)
	}

	if err != nil {
		switch {
		case errors.Is(err, appkitauth.ErrForbidden):
			s.logger.DebugContext(
				r.Context(), "initial setup rejected",
				"event", "initial_setup_rejected",
				"reason", "invalid_setup_authorization",
			)
		case errors.Is(err, accounts.ErrInvalidLocalInput):
			s.logger.DebugContext(
				r.Context(), "initial setup rejected",
				"event", "initial_setup_rejected",
				"reason", "invalid_local_input",
			)
		}

		return err
	}

	// Disable setup as soon as the database commit succeeds, even if the
	// subsequent session creation fails.
	s.setupRequired.Store(false)

	s.logger.InfoContext(
		r.Context(), "initial administrator created",
		"event", "initial_setup_completed",
	)

	// External deployments must explicitly choose provider sign-in or local recovery.
	if s.mode != appkitauth.ModeLocal {
		return nil
	}
	// A setup commit cannot be rolled back if issuing a session fails; normal login remains available.
	sessionToken, err := s.startLocalSession(r.Context(), user, credentialHash)
	if err != nil {
		return err
	}

	http.SetCookie(w, s.cookies.Cookie(sessionToken, false))

	return nil
}

// SignInLocal verifies persisted bcrypt credentials and issues a browser session.
func (s *Service) SignInLocal(w http.ResponseWriter, r *http.Request, username, password string) error {
	if !s.LocalLoginEnabled() {
		s.logger.DebugContext(
			r.Context(), "local sign-in rejected",
			"event", "local_authentication_rejected",
			"reason", "local_login_disabled",
		)
		return appkitauth.ErrForbidden
	}

	sessionToken, err := s.authenticateLocal(r.Context(), username, password)
	if err != nil {
		if errors.Is(err, appkitauth.ErrInvalidCredentials) || errors.Is(err, appkitauth.ErrForbidden) {
			s.logger.DebugContext(
				r.Context(), "local sign-in rejected",
				"event", "local_authentication_rejected",
				"reason", "credentials_rejected",
			)
		}

		return err
	}

	http.SetCookie(w, s.cookies.Cookie(sessionToken, false))

	return nil
}

// authenticateLocal verifies a password snapshot before issuing a session bound to that snapshot.
func (s *Service) authenticateLocal(ctx context.Context, username, password string) (string, error) {
	username = strings.TrimSpace(username)
	hash, err := s.repository.LookupCredential(ctx, username)
	if errors.Is(err, accounts.ErrNotFound) {
		return "", appkitauth.ErrInvalidCredentials
	}

	if err != nil {
		return "", err
	}

	if err := local.VerifyPassword(hash, password); err != nil {
		return "", appkitauth.ErrInvalidCredentials
	}

	return s.startLocalSession(ctx, User{
		Name:  username,
		Local: true,
	}, hash)
}

// startLocalSession uses a request-local session adapter to atomically recheck the verified credential.
func (s *Service) startLocalSession(ctx context.Context, user User, credentialHash string) (string, error) {
	// Copy the manager rather than mutating the shared session configuration.
	manager := s.sessions
	manager.Store = sessionStore{
		repository:     s.repository,
		credentialHash: credentialHash,
	}

	token, err := manager.Start(ctx, user)
	if errors.Is(err, accounts.ErrNotFound) {
		return "", appkitauth.ErrInvalidCredentials
	}

	return token, err
}
