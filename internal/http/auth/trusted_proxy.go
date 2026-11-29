package auth

import (
	"errors"
	"net/http"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/containeroo/appkit/auth/proxy"
)

// proxyIssuer namespaces trusted-proxy subjects in the local account directory.
const proxyIssuer = "warden-webui-proxy"

// newTrustedProxy validates trusted peers and resolves externally verified administrators.
func newTrustedProxy(cfg proxy.Config, resolve proxy.Resolver[User]) (*proxy.Authenticator[User], error) {
	authenticator, err := proxy.New(cfg, proxyIssuer, resolve)
	if err != nil {
		return nil, err
	}

	return &authenticator, nil
}

// authenticateProxy logs why Appkit could not extract a trusted identity.
func (s *Service) authenticateProxy(r *http.Request) (User, error) {
	user, err := s.proxy.Authenticate(r)
	if !errors.Is(err, appkitauth.ErrUnauthenticated) {
		return user, err
	}

	// Recheck the pure peer predicate only on rejection; Appkit owns the authentication decision.
	reason := "missing_identity_headers"
	if !s.proxy.Trust(r) {
		reason = "untrusted_proxy"
	}

	s.logger.DebugContext(r.Context(), "trusted proxy authentication rejected",
		"event", "proxy_authentication_rejected",
		"reason", reason,
		"username_headers", s.proxy.UsernameHeaders,
		"email_headers", s.proxy.EmailHeaders,
	)

	return user, err
}
