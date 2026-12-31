package endpoint

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
	"github.com/gi8lino/warden-webui/internal/http/auth"
	"github.com/gi8lino/warden-webui/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// overviewHandlerAPI records the requests forwarded by the browser handlers.
type overviewHandlerAPI struct {
	// API supplies unused operations.
	API
	// revision captures the decision history filter.
	revision client.RevisionFilter
	// delivery captures the delivery filter.
	delivery client.DeliveryFilter
	// items supplies the current delivery page.
	items []model.DeliveryOverview
	// health supplies destination counts for the summary.
	health []model.DestinationHealth
	// healthErr simulates unavailable aggregate delivery health.
	healthErr error
	// err simulates a failed primary query.
	err error
	// calls counts primary queries.
	calls int
}

// ListDecisionHistory records the filter and returns an anchored page.
func (a *overviewHandlerAPI) ListDecisionHistory(_ context.Context, filter client.RevisionFilter) (model.RevisionPage, error) {
	a.calls++
	a.revision = filter
	return model.RevisionPage{
		Page:            filter.Page,
		NextPage:        3,
		ThroughSequence: 77,
	}, a.err
}

// ListDeliveries records the filter and returns a current delivery page.
func (a *overviewHandlerAPI) ListDeliveries(_ context.Context, filter client.DeliveryFilter) (model.DeliveryOverviewPage, error) {
	a.calls++
	a.delivery = filter
	return model.DeliveryOverviewPage{Page: filter.Page, Items: a.items}, a.err
}

// DeliveryHealth reports the configured optional health-query failure.
func (a *overviewHandlerAPI) DeliveryHealth(context.Context) ([]model.DestinationHealth, error) {
	return a.health, a.healthErr
}

func TestOverviewBrowserHandlers(t *testing.T) {
	t.Parallel()
	pages, err := NewPages(web.Assets, "/ui", appkitauth.ModeLocal, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "", "test")
	require.NoError(t, err)

	t.Run("history canonicalizes IP and keeps the sequence in navigation", func(t *testing.T) {
		t.Parallel()
		api := &overviewHandlerAPI{}
		request := httptest.NewRequest(http.MethodGet, "/ui/ban-history?page=2&state=banned&ip=::ffff:203.0.113.42&through-sequence=77", nil)
		request = auth.WithUser(request, auth.User{Name: "operator"})
		response := httptest.NewRecorder()
		BanHistory(api, pages)(response, request)

		require.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, client.RevisionFilter{
			Page:            2,
			IP:              "203.0.113.42",
			State:           model.DecisionState("banned"),
			ThroughSequence: 77,
		}, api.revision)
		assert.Contains(t, response.Body.String(), "No recorded revisions match these filters.")
		assert.Contains(t, response.Body.String(), "page=3&amp;state=banned&amp;through-sequence=77")
	})
	t.Run("history rejects nonpositive sequence before querying", func(t *testing.T) {
		t.Parallel()
		api := &overviewHandlerAPI{}
		response := httptest.NewRecorder()
		BanHistory(api, pages)(response, httptest.NewRequest(http.MethodGet, "/ui/ban-history?through-sequence=0", nil))

		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Zero(t, api.calls)
	})
	t.Run("history rejects invalid state before querying", func(t *testing.T) {
		t.Parallel()
		api := &overviewHandlerAPI{}
		response := httptest.NewRecorder()
		BanHistory(api, pages)(response, httptest.NewRequest(http.MethodGet, "/ui/ban-history?state=invalid", nil))

		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Zero(t, api.calls)
	})
	t.Run("only exhausted releases show the block warning", func(t *testing.T) {
		t.Parallel()
		api := &overviewHandlerAPI{items: []model.DeliveryOverview{
			{DecisionID: "a", IPAddress: "203.0.113.1", Destination: "edge", DesiredState: "unbanned", Status: "exhausted"},
			{DecisionID: "b", IPAddress: "203.0.113.2", Destination: "edge", DesiredState: "banned", Status: "exhausted"},
			{DecisionID: "c", IPAddress: "203.0.113.3", Destination: "edge", DesiredState: "unbanned", Status: "delivered"},
		}}
		response := httptest.NewRecorder()
		request := auth.WithUser(httptest.NewRequest(http.MethodGet, "/ui/deliveries", nil), auth.User{Name: "operator"})
		Deliveries(api, pages)(response, request)
		require.Equal(t, http.StatusOK, response.Code)
		body := response.Body.String()
		assert.Contains(t, body, "edge may still block 203.0.113.1")
		assert.NotContains(t, body, "may still block 203.0.113.2")
		assert.NotContains(t, body, "may still block 203.0.113.3")
		assert.Contains(t, body, "/ui/bans/a#current-deliveries")
		assert.Contains(t, body, "/ui/bans/b/retry")
		assert.NotContains(t, body, "/ui/bans/c/retry")
		assert.NotContains(t, body, "health-table")
	})

	t.Run("deliveries remain usable when health is unavailable", func(t *testing.T) {
		t.Parallel()
		api := &overviewHandlerAPI{healthErr: errors.New("private upstream details")}
		request := httptest.NewRequest(http.MethodGet, "/ui/deliveries?page=2&status=exhausted&destination=edge&notice=retry-queued", nil)
		request = auth.WithUser(request, auth.User{Name: "operator"})
		response := httptest.NewRecorder()
		Deliveries(api, pages)(response, request)

		require.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, client.DeliveryFilter{
			Page:        2,
			Status:      model.DeliveryExhausted,
			Destination: "edge",
		}, api.delivery)
		assert.Contains(t, response.Body.String(), "Enforcement</h1>")
		assert.Contains(t, response.Body.String(), "Destination health is unavailable.")
		assert.Contains(t, response.Body.String(), "Delivery retry queued.")
		assert.NotContains(t, response.Body.String(), "private upstream details")
	})
	t.Run("deliveries reject historical status before querying", func(t *testing.T) {
		t.Parallel()
		api := &overviewHandlerAPI{}
		response := httptest.NewRecorder()
		Deliveries(api, pages)(response, httptest.NewRequest(http.MethodGet, "/ui/deliveries?status=superseded", nil))

		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Zero(t, api.calls)
	})

	t.Run("primary query failure displays a safe error", func(t *testing.T) {
		t.Parallel()
		api := &overviewHandlerAPI{err: errors.New("private upstream details")}
		response := httptest.NewRecorder()
		BanHistory(api, pages)(response, httptest.NewRequest(http.MethodGet, "/ui/ban-history", nil))

		assert.Equal(t, http.StatusBadGateway, response.Code)
		assert.Contains(t, response.Body.String(), "Warden is currently unavailable.")
		assert.NotContains(t, response.Body.String(), "private upstream details")
	})
}
