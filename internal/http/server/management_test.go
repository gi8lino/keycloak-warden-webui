package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gi8lino/keycloak-warden/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ListBans supplies one filtered directory page for browser tests.
func (a *fakeAPI) ListBans(ctx context.Context, f model.BanFilter) (model.BanPage, error) {
	item, err := a.GetBan(ctx, "")
	return model.BanPage{Items: []model.BanSummary{{Decision: item.Decision, State: item.State, Enforcement: item.Enforcement, Rule: item.Incident.Rule, RealmID: item.Incident.RealmID}}, Page: f.Page, NextPage: f.Page + 1}, err
}

// GetBan attaches a Keycloak rule occurrence to the test decision.
func (a *fakeAPI) GetBan(ctx context.Context, id string) (model.BanDetails, error) {
	record, err := a.Get(ctx, id)
	return model.BanDetails{Record: record, State: "active", Enforcement: "exhausted", Incident: &model.Incident{Rule: "brute-force", RealmID: "hq", ClientID: "portal", UserID: "<actor>", Count: 5, Threshold: 5, Window: "1m"}}, err
}

// Activity includes a delivery attempt with operator-visible error text.
func (a *fakeAPI) Activity(_ context.Context, id string, page int) (model.ActivityPage, error) {
	event := model.ActivityEvent{DecisionID: id, TimelineEvent: model.TimelineEvent{Kind: model.TimelineAttempt, Action: "failed", Detail: "<test-error>"}}
	return model.ActivityPage{Items: []model.ActivityEvent{event}, Page: page, NextPage: page + 1}, nil
}

// SystemStatus combines a health row and the test maintenance snapshot.
func (a *fakeAPI) SystemStatus(ctx context.Context) (model.SystemStatus, error) {
	tasks, err := a.MaintenanceStatus(ctx)
	if err != nil {
		return model.SystemStatus{}, err
	}

	workers, err := a.WorkerStatus(ctx)
	return model.SystemStatus{Workers: workers, Maintenance: tasks, Destinations: []model.DestinationHealth{{Destination: "edge", Exhausted: 2}}}, err
}

func TestManagementPages(t *testing.T) {
	t.Parallel()
	const decision = "/ui/bans/018f1234-5678-7000-8000-000000000001"
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/ui/?state=all&q=hq&destination=edge", []string{"Bans</h1>", "brute-force", "edge", "/ui/?destination=edge&amp;page=2&amp;q=hq&amp;state=all"}},
		{"/ui/reviews/018f1234-5678-7000-8000-000000000001", []string{"data-review", "portal", "&lt;actor&gt;", "&lt;test-error&gt;", "Release ban", "data-tab=\"history\"", "?page=2"}},
		{"/ui/reviews/018f1234-5678-7000-8000-000000000099", []string{"Recorded · No ban", "audit", "staff", "&lt;actor&gt;"}},
		{decision, []string{"Latest linked Keycloak incident", "portal", "&lt;actor&gt;", "5 / 5 in 1m", "&lt;test-error&gt;", decision + "?page=2#activity", `data-category="enforcement"`, `data-kind="incidents"`}},
		{"/ui/activity", []string{"Activity</h1>", "&lt;test-error&gt;", "/ui/notifications", "/ui/activity?page=2"}},
		{"/ui/configuration", []string{"Configuration</h1>", "Detection rules", "Enforcement destinations", "Notification destinations", "cloudflare", "Manual default", "<td>Yes</td>", "LOGIN_ERROR", "5 in 1m", "15m", "alerts", "&lt;rule&gt;"}},
		{"/ui/system", []string{"System</h1>", "Scheduled tasks", "Background workers", "/ui/system/maintenance"}},
		{"/ui/deliveries/overview", []string{"Deliveries</h1>", "Destination health", "edge", "/ui/deliveries?destination=edge", "Enforcement queue", "Notification queue"}},
		{"/ui/system/maintenance", []string{"Scheduled tasks", "Run details", "Retention",
			`formaction="/ui/system/prune" aria-label="Run database cleanup"`,
			`formaction="/ui/system/optimize" aria-label="Run SQLite optimization"`}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			app, _, _ := testHandlers(t, "/ui")
			w := httptest.NewRecorder()
			app.ServeHTTP(w, authenticatedRequest(http.MethodGet, tc.path, ""))
			require.Equal(t, http.StatusOK, w.Code)
			for _, want := range tc.want {
				assert.Contains(t, w.Body.String(), want)
			}
			assert.NotContains(t, w.Body.String(), "<test-error>")
			assert.NotContains(t, w.Body.String(), `aria-label="Decision"`)
		})
	}
}

// Configuration supplies a rule with both enforcement and notification targets.
func (a *fakeAPI) Configuration(ctx context.Context) (model.Configuration, error) {
	catalog, err := a.Destinations(ctx)
	if err != nil {
		return model.Configuration{}, err
	}

	catalog.Items = append(catalog.Items, model.Destination{Name: "alerts", Provider: "webhook", Role: "notification"})
	return model.Configuration{
		Destinations: catalog,
		Rules: []model.DetectionRule{{
			Name: "<rule>", Kind: "user", Events: []string{"LOGIN_ERROR"},
			GroupBy: "ip", Threshold: 5, Window: "1m", BanDuration: "15m",
			Destinations: []string{"edge"}, Notify: []string{"alerts"},
		}},
	}, nil
}

// Review supplies linked and standalone records without an upstream socket.
func (a *fakeAPI) Review(ctx context.Context, id string, page int) (model.Review, error) {
	feed, err := a.Activity(ctx, id, page)
	if err != nil {
		return model.Review{}, err
	}
	if id == "018f1234-5678-7000-8000-000000000099" {
		return model.Review{Recorded: &model.Incident{Rule: "audit", GroupKey: "staff", UserID: "<actor>"}, Timeline: feed}, nil
	}
	ban, err := a.GetBan(ctx, id)
	return model.Review{Ban: &ban, Timeline: feed}, err
}
