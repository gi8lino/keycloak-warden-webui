package server

import (
	"net/http"

	"github.com/gi8lino/warden-webui/internal/http/auth"
	"github.com/gi8lino/warden-webui/internal/http/middleware"
)

// browserAccess composes the browser authentication policies.
type browserAccess struct {
	// authenticate verifies administrator access.
	authenticate func(http.Handler) http.Handler
	// identity provides the current initial setup state.
	identity *auth.Service
}

// newBrowserAccess initializes the middleware shared by protected browser routes.
func newBrowserAccess(config Config) browserAccess {
	return browserAccess{
		authenticate: middleware.Authenticate(config.Identity, config.Logger, config.Pages.Problem),
		identity:     config.Identity,
	}
}

// authenticated requires a verified administrator.
func (a browserAccess) authenticated(handler http.Handler) http.Handler {
	return a.authenticate(handler)
}

// dashboard redirects fresh installations to setup before authentication.
func (a browserAccess) dashboard(handler http.Handler) http.Handler {
	protected := a.authenticated(handler)
	if a.identity.SetupRequired() {
		return middleware.RedirectToSetup(a.identity)(protected)
	}

	return protected
}
