package server

import (
	"net/http"

	"github.com/gi8lino/warden-webui/internal/http/endpoint"
)

// registerAdminRoutes protects every Warden administration page and form.
func registerAdminRoutes(mux *http.ServeMux, config Config) {
	access := newBrowserAccess(config)

	registerAccountRoutes(mux, config, access)
	registerBanRoutes(mux, config, access)
	registerIncidentRoutes(mux, config, access)
	registerNotificationRoutes(mux, config, access)
	registerMaintenanceRoutes(mux, config, access)
}

// registerAccountRoutes registers administrator management and account preferences.
func registerAccountRoutes(mux *http.ServeMux, config Config, access browserAccess) {
	mux.Handle("GET /admin/users", access.authenticated(endpoint.Users(config.Identity, config.Pages)))
	mux.Handle("POST /admin/users", access.authenticated(endpoint.UpdateUser(config.Identity, config.Pages)))

	mux.Handle("POST /preferences/profile", access.authenticated(endpoint.SaveProfile(config.Identity, config.Pages)))
	mux.Handle("POST /preferences/theme", access.authenticated(http.HandlerFunc(config.Pages.SaveTheme)))
	mux.Handle("GET /preferences", access.authenticated(endpoint.Preferences(config.Pages)))

	mux.Handle("GET /account/password", access.authenticated(endpoint.PasswordPage(config.Identity, config.Pages)))
	mux.Handle("POST /account/password", access.authenticated(endpoint.ChangePassword(config.Identity, config.Pages)))
	mux.Handle("POST /logout", access.authenticated(endpoint.Logout(config.Identity, config.Pages)))
}

// registerBanRoutes registers ban administration and enforcement delivery routes.
func registerBanRoutes(mux *http.ServeMux, config Config, access browserAccess) {
	mux.Handle("GET /{$}", access.dashboard(endpoint.BanDirectory(config.Warden, config.Pages)))
	mux.Handle("GET /reviews/{id}", access.authenticated(endpoint.Review(config.Warden, config.Pages)))
	mux.Handle("GET /activity", access.authenticated(endpoint.Activity(config.Warden, config.Pages)))
	mux.Handle("GET /configuration", access.authenticated(endpoint.Configuration(config.Warden, config.Pages)))
	mux.Handle("GET /deliveries/overview", access.authenticated(endpoint.DeliveryOverview(config.Warden, config.Pages)))
	mux.Handle("GET /system/maintenance", access.authenticated(endpoint.Maintenance(config.Warden, config.Pages)))
	mux.Handle("GET /system", access.authenticated(endpoint.System(config.Warden, config.Pages)))
	mux.Handle("GET /ban-history", access.authenticated(endpoint.BanHistory(config.Warden, config.Pages)))
	mux.Handle("GET /deliveries", access.authenticated(endpoint.Deliveries(config.Warden, config.Pages)))

	mux.Handle("GET /bans/{id}", access.authenticated(endpoint.InspectBan(config.Warden, config.Pages)))
	mux.Handle("POST /bans", access.authenticated(endpoint.CreateBan(config.Warden, config.Pages)))
	mux.Handle("POST /bans/{id}/release", access.authenticated(endpoint.ReleaseBan(config.Warden, config.Pages)))
	mux.Handle("POST /bans/{id}/retry", access.authenticated(endpoint.RetryDelivery(config.Warden, config.Pages)))
}

// registerIncidentRoutes registers the incident list.
func registerIncidentRoutes(mux *http.ServeMux, config Config, access browserAccess) {
	incidents := access.authenticated(endpoint.Incidents(config.Warden, config.Pages))

	mux.Handle("GET /incidents", incidents)
}

// registerNotificationRoutes registers notification history and retry routes.
func registerNotificationRoutes(mux *http.ServeMux, config Config, access browserAccess) {
	mux.Handle("GET /notifications", access.authenticated(endpoint.Notifications(config.Warden, config.Pages)))
	mux.Handle("GET /notifications/{id}/attempts", access.authenticated(endpoint.NotificationAttempts(config.Warden, config.Pages)))
	mux.Handle("POST /notifications/{id}/retry", access.authenticated(endpoint.RetryNotification(config.Warden, config.Pages)))
}

// registerMaintenanceRoutes registers maintenance status and operations.
func registerMaintenanceRoutes(mux *http.ServeMux, config Config, access browserAccess) {
	mux.Handle("POST /system/{operation}", access.authenticated(endpoint.RunMaintenance(config.Warden, config.Pages)))
}
