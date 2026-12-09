package endpoint

import (
	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
	"github.com/gi8lino/warden-webui/internal/accounts"
)

// dashboardView contains active bans, routing choices and cursor navigation.
type dashboardView struct {
	// Bans are Warden's current active decisions.
	Bans []model.Record
	// BanTargets lists selectable enforcement destinations.
	BanTargets []destinationChoice
	// NotifyTargets lists selectable notification destinations.
	NotifyTargets []destinationChoice
	// ObserveOnly disables new manual bans.
	ObserveOnly bool
	// Cursor provides navigation for cursor-paginated listings.
	Cursor cursorNavigation
}

// banDetailView contains one decision and its delivery history.
type banDetailView struct {
	// Ban is the selected persisted decision.
	Ban model.Record
	// BanTargets lists selectable enforcement destinations.
	BanTargets []destinationChoice
	// NotifyTargets lists selectable notification destinations.
	NotifyTargets []destinationChoice
	// History provides navigation and current delivery progress for decision details.
	History deliveryHistoryView
}

// banHistoryView contains one page of immutable decision changes.
type banHistoryView struct {
	// Revisions contains one page of immutable ban and release changes.
	Revisions model.RevisionPage
	// Overview supplies filtering and pagination for cross-decision pages.
	Overview overviewNavigation
}

// deliveriesView contains destination delivery progress and overview navigation.
type deliveriesView struct {
	// DeliveryList contains one page of current destination reconciliation states.
	DeliveryList model.DeliveryOverviewPage
	// DeliveryHealth aggregates current status across every delivery page.
	DeliveryHealth []model.DestinationHealth
	// HealthUnavailable indicates the aggregate query failed.
	HealthUnavailable bool
	// Overview supplies filtering and pagination for cross-decision pages.
	Overview overviewNavigation
}

// timelineView contains the chronological decision audit page.
type timelineView struct {
	// Timeline contains the selected chronological audit page.
	Timeline model.TimelinePage
	// Overview supplies filtering and pagination for cross-decision pages.
	Overview overviewNavigation
}

// incidentsView contains the incident page, selected filters and cursor navigation.
type incidentsView struct {
	// Incidents contains the selected page of detection incidents.
	Incidents model.IncidentPage
	// IncidentFilter retains the selected rule and event kind.
	IncidentFilter client.IncidentFilter
	// Cursor provides navigation for cursor-paginated listings.
	Cursor cursorNavigation
}

// notificationsView contains one page of notification deliveries.
type notificationsView struct {
	// Notifications contains the selected notification delivery page.
	Notifications model.NotificationPage
	// Cursor provides navigation for cursor-paginated listings.
	Cursor cursorNavigation
}

// notificationAttemptsView contains recorded attempts for one notification.
type notificationAttemptsView struct {
	// NotificationID identifies the selected notification delivery.
	NotificationID string
	// NotificationAttempts contains the selected page of recorded sends.
	NotificationAttempts model.NotificationAttemptPage
	// Cursor provides navigation for cursor-paginated listings.
	Cursor cursorNavigation
}

// maintenanceView contains housekeeping and worker status.
type maintenanceView struct {
	// Maintenance contains the maintenance scheduler state.
	Maintenance model.Maintenance
	// Workers is the optional live status of Warden background workers.
	Workers *model.Workers
	// WorkersUnavailable explains why a worker snapshot could not be read.
	WorkersUnavailable string
}

// usersView contains the administrator directory and identity approval settings.
type usersView struct {
	// Users lists administrator accounts on the administration page.
	Users []accounts.LocalUser
	// Links shows the verified identities assigned to accounts.
	Links []accounts.IdentityLink
	// Pending contains verified subjects awaiting a local account assignment.
	Pending []string
	// LocalLoginEnabled permits creation of local password accounts.
	LocalLoginEnabled bool
	// RegistrationEnabled indicates whether external accounts are automatically provisioned.
	RegistrationEnabled bool
}
