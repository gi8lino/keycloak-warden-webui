package endpoint

import (
	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
	"github.com/gi8lino/warden-webui/internal/accounts"
)

// dashboardView contains the filtered directory and manual routing choices.
type dashboardView struct {
	// Directory contains the current page and filters.
	Directory directoryView
	// BanTargets lists selectable enforcement destinations.
	BanTargets []destinationChoice
	// NotifyTargets lists selectable notification destinations.
	NotifyTargets []destinationChoice
	// ObserveOnly disables new manual bans.
	ObserveOnly bool
}

// banDetailView contains one decision and its delivery history.
type banDetailView struct {
	// activityView presents the same timeline as the review dialog.
	activityView
	// FeedUnavailable distinguishes an API failure from an empty history.
	FeedUnavailable bool
	// Ban holds the current decision and linked Keycloak context.
	Ban model.BanDetails
	// BanTargets lists selectable enforcement destinations.
	BanTargets []destinationChoice
	// NotifyTargets lists selectable notification destinations.
	NotifyTargets []destinationChoice
	// CanBan enables a new manual ban when enforcement is configured.
	CanBan bool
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

	// Destinations includes the selected destination even when health is unavailable.
	Destinations []string
	// HealthUnavailable indicates the aggregate query failed.
	HealthUnavailable bool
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

// deliveryOverviewView combines global delivery counts with a page of destinations.
type deliveryOverviewView struct {
	// Delivered counts acknowledged current enforcement revisions.
	Delivered int64
	// ExhaustedUnbans counts releases requiring operator intervention.
	ExhaustedUnbans int64
	// DeliveryHealth reports current destination counts.
	DeliveryHealth []model.DestinationHealth
	// Overview navigates health rows.
	Overview overviewNavigation
	// Workers contains the current worker snapshot.
	Workers model.Workers
}

// usersView contains the administrator directory and identity approval settings.
type usersView struct {
	// Search filters administrator names before pagination.
	Search string
	// Directory contains all accounts for identity assignment.
	Directory []accounts.LocalUser
	// UserPages navigates local administrators.
	UserPages pagination
	// LinkPages navigates verified identities.
	LinkPages pagination
	// PendingPages navigates sign-in requests.
	PendingPages pagination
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
