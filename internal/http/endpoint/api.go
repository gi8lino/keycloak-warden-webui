package endpoint

import (
	"context"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// API describes the Warden administration operations required by browser endpoints.
type API interface {
	// ListActivePage reads a bounded live active-ban page.
	ListActivePage(context.Context, string) (model.ActiveBanPage, error)
	ListDecisionHistory(context.Context, client.RevisionFilter) (model.RevisionPage, error)
	ListDeliveries(context.Context, client.DeliveryFilter) (model.DeliveryOverviewPage, error)
	// DeliveryHealth reports aggregate current destination progress.
	DeliveryHealth(context.Context) ([]model.DestinationHealth, error)
	// DecisionTimeline retrieves a bounded chronological audit page.
	DecisionTimeline(context.Context, string, int) (model.TimelinePage, error)
	// RetryDelivery queues one exhausted revision using the authenticated operator identity.
	RetryDelivery(context.Context, model.RetryRequest) error
	// ListIncidents reads named detection rule threshold hits.
	ListIncidents(context.Context, client.IncidentFilter) (model.IncidentPage, error)
	// ListNotifications reads retained occurrence delivery records.
	ListNotifications(context.Context, string) (model.NotificationPage, error)
	// NotificationAttempts reads completed sends for a notification.
	NotificationAttempts(context.Context, string, int64) (model.NotificationAttemptPage, error)
	// RetryNotification queues an exhausted notification with the authenticated actor.
	RetryNotification(context.Context, string, model.NotificationRetryRequest) error
	Get(context.Context, string) (model.Record, error)
	// GetPageThroughRevision retrieves a bounded delivery-history page.
	GetPageThroughRevision(context.Context, string, int, int64) (model.Record, error)
	Ban(context.Context, client.ManualBanRequest) (model.Record, error)
	Unban(context.Context, string, model.ManualRouting) (model.Record, error)
	// Destinations exposes the server’s configured manual-action choices.
	Destinations(context.Context) (model.DestinationCatalog, error)
	// WorkerStatus reads Warden worker snapshots and persistent delivery statistics.
	WorkerStatus(context.Context) (model.Workers, error)
	MaintenanceStatus(context.Context) (model.Maintenance, error)
	// PruneObservations requests Warden’s retention cleanup, including eligible resolved decisions.
	PruneObservations(context.Context) (model.Maintenance, error)
	// OptimizeDatabase requests query-planner optimization and conditional incremental compaction.
	OptimizeDatabase(context.Context) (model.Maintenance, error)
}
