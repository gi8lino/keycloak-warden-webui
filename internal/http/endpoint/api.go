package endpoint

import (
	"context"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// API combines the capabilities required when wiring all browser routes.
type API interface {
	reviewReader
	banDirectory
	banInspector
	banWriter
	revisionReader
	deliveryReader
	deliveryWriter
	incidentReader
	notificationReader
	notificationWriter
	configurationReader
	systemReader
	maintenanceWriter
}

// banDirectory supplies the ban directory.
type banDirectory interface {
	// ListBans reads one filtered directory page.
	ListBans(context.Context, model.BanFilter) (model.BanPage, error)
	// Destinations exposes the server’s configured manual-action choices.
	Destinations(context.Context) (model.DestinationCatalog, error)
}

// activityReader supplies the activity feed.
type activityReader interface {
	// Activity reads global or decision-specific events.
	Activity(context.Context, string, int) (model.ActivityPage, error)
}

// banInspector supplies one decision.
type banInspector interface {
	// GetBan reads current state and linked incident context together.
	GetBan(context.Context, string) (model.BanDetails, error)
	// GetPageThroughRevision retrieves a bounded delivery-history page.
	GetPageThroughRevision(context.Context, string, int, int64) (model.Record, error)
	activityReader
	// Destinations exposes the server’s configured manual-action choices.
	Destinations(context.Context) (model.DestinationCatalog, error)
}

// banWriter supplies manual ban changes.
type banWriter interface {
	// Ban creates or extends a manual ban using the requested duration and routing.
	Ban(context.Context, client.ManualBanRequest) (model.Record, error)
	// Unban releases all or selected ban sources using the requested routing.
	Unban(context.Context, string, model.ManualRouting) (model.Record, error)
}

// revisionReader supplies the revision journal.
type revisionReader interface {
	// ListDecisionHistory reads a filtered page of committed decision revisions.
	ListDecisionHistory(context.Context, client.RevisionFilter) (model.RevisionPage, error)
}

// deliveryReader supplies the delivery status page.
type deliveryReader interface {
	// ListDeliveries reads a filtered page of current-revision delivery states.
	ListDeliveries(context.Context, client.DeliveryFilter) (model.DeliveryOverviewPage, error)
	// DeliveryHealth reports aggregate current destination progress.
	DeliveryHealth(context.Context) ([]model.DestinationHealth, error)
}

// deliveryWriter supplies delivery retries.
type deliveryWriter interface {
	// RetryDelivery queues one exhausted revision using the authenticated operator identity.
	RetryDelivery(context.Context, model.RetryRequest) error
}

// incidentReader supplies the incident list.
type incidentReader interface {
	// ListIncidents reads named detection rule threshold hits.
	ListIncidents(context.Context, client.IncidentFilter) (model.IncidentPage, error)
}

// notificationReader supplies notification history.
type notificationReader interface {
	// ListNotifications reads retained occurrence delivery records.
	ListNotifications(context.Context, string) (model.NotificationPage, error)
	// NotificationAttempts reads completed sends for a notification.
	NotificationAttempts(context.Context, string, int64) (model.NotificationAttemptPage, error)
}

// notificationWriter supplies notification retries.
type notificationWriter interface {
	// RetryNotification queues an exhausted notification with the authenticated actor.
	RetryNotification(context.Context, string, model.NotificationRetryRequest) error
}

// configurationReader supplies effective rules and destinations.
type configurationReader interface {
	// Configuration reads effective detection rules and routing settings.
	Configuration(context.Context) (model.Configuration, error)
}

// systemReader supplies the system page.
type systemReader interface {
	// SystemStatus reads health, maintenance and worker state.
	SystemStatus(context.Context) (model.SystemStatus, error)
}

// maintenanceWriter supplies manual maintenance tasks.
type maintenanceWriter interface {
	// PruneObservations requests Warden’s retention cleanup, including eligible resolved decisions.
	PruneObservations(context.Context) (model.Maintenance, error)
	// OptimizeDatabase requests query-planner optimization and conditional incremental compaction.
	OptimizeDatabase(context.Context) (model.Maintenance, error)
}
