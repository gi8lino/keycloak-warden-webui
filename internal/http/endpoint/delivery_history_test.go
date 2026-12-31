package endpoint

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
	"github.com/gi8lino/warden-webui/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHistoryQueries(t *testing.T) {
	t.Parallel()

	t.Run("default page", func(t *testing.T) {
		t.Parallel()

		page, revision, _, err := parseHistoryQuery("")
		require.NoError(t, err)
		assert.Equal(t, 1, page)
		assert.Zero(t, revision)
	})

	t.Run("pinned history page", func(t *testing.T) {
		t.Parallel()

		page, revision, _, err := parseHistoryQuery("delivery-page=2&through=9")
		require.NoError(t, err)
		assert.Equal(t, 2, page)
		assert.EqualValues(t, 9, revision)
	})

	t.Run("rejects duplicate selectors", func(t *testing.T) {
		t.Parallel()

		_, _, _, err := parseHistoryQuery("delivery-page=1&delivery-page=2")

		require.Error(t, err)
	})

	t.Run("rejects nonpositive page", func(t *testing.T) {
		t.Parallel()

		_, _, _, err := parseHistoryQuery("delivery-page=0")

		require.Error(t, err)
	})

	t.Run("rejects invalid revision", func(t *testing.T) {
		t.Parallel()

		_, _, _, err := parseHistoryQuery("through=-1")

		require.Error(t, err)
	})

	t.Run("rejects overflowing page", func(t *testing.T) {
		t.Parallel()

		_, _, _, err := parseHistoryQuery("delivery-page=99999999999999999999999999")

		require.Error(t, err)
	})

	t.Run("rejects unknown selectors", func(t *testing.T) {
		t.Parallel()

		_, _, _, err := parseHistoryQuery("other=1")

		require.Error(t, err)
	})
}

func TestHistoryNavigation(t *testing.T) {
	t.Parallel()

	t.Run("pins both directions to the original revision", func(t *testing.T) {
		t.Parallel()

		view := historyView("/ui", "018f1234-5678-7000-8000-000000000001", 2, 9, 3, 0, nil, nil)

		assert.Equal(t, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=1&through=9#delivery-history", view.Previous)
		assert.Equal(t, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=3&through=9#delivery-history", view.Next)
	})

	t.Run("refreshes the latest page at the history section", func(t *testing.T) {
		t.Parallel()

		view := historyView("/ui", "018f1234-5678-7000-8000-000000000001", 2, 9, 0, 0, nil, nil)

		assert.Equal(t, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=1#delivery-history", view.Latest)
		assert.Empty(t, view.Next)
	})

	t.Run("later pages still navigate within the pinned revision", func(t *testing.T) {
		t.Parallel()

		view := historyView("/ui", "018f1234-5678-7000-8000-000000000001", 3, 9, 4, 0, nil, nil)

		assert.Equal(t, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=2&through=9#delivery-history", view.Previous)
		assert.Equal(t, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=4&through=9#delivery-history", view.Next)
	})
}

// historyAPI serves different snapshots for current state and historical deliveries.
type historyAPI struct {
	// t checks the requested page and revision fence.
	t *testing.T
	// current is the decision returned by the first read.
	current model.Record
	// history can include a later revision than the current snapshot.
	history model.Record
	// page is the expected delivery page.
	page int
	// through is the maximum revision visible in history.
	through int64
}

// GetBan returns the initial snapshot.
func (a historyAPI) GetBan(context.Context, string) (model.BanDetails, error) {
	return model.BanDetails{Record: a.current}, nil
}

// GetPageThroughRevision verifies that the handler preserves the original revision.
func (a historyAPI) GetPageThroughRevision(_ context.Context, id string, page int, through int64) (model.Record, error) {
	a.t.Helper()
	assert.Equal(a.t, a.current.Decision.ID, id)
	assert.Equal(a.t, a.page, page)
	assert.Equal(a.t, a.through, through)
	return a.history, nil
}

// Destinations returns an empty routing catalog.
func (historyAPI) Destinations(context.Context) (model.DestinationCatalog, error) {
	return model.DestinationCatalog{}, nil
}

// Activity supplies an empty feed independent of delivery history.
func (historyAPI) Activity(context.Context, string, int) (model.ActivityPage, error) {
	return model.ActivityPage{Page: 1}, nil
}

func TestDeliveryHistoryPage(t *testing.T) {
	t.Parallel()

	record := model.Record{
		Decision: model.Decision{
			ID:       "018f1234-5678-7000-8000-000000000001",
			Revision: 9,
		},
		Deliveries: []model.Acknowledgement{{
			Destination:     "receiver",
			DesiredRevision: 9,
			Revision:        8,
		}},
		CurrentDeliveries: []model.Delivery{{
			Destination: "receiver",
			Revision:    9,
			Status:      model.DeliveryRetrying,
		}},
		DeliveryHistory: []model.Delivery{{
			Destination: "receiver",
			Revision:    9,
			Status:      model.DeliveryRetrying,
		}},
	}
	older := record
	older.HistoryPage = 2
	older.HistoryNextPage = 3
	older.DeliveryHistory = []model.Delivery{{
		Destination: "receiver", Revision: 8,
		Status: model.DeliveryDelivered, AttemptsTruncated: true,
		Attempts: []model.DeliveryAttempt{
			{
				Number:  1,
				At:      time.Now(),
				Outcome: model.AttemptFailed,
				Error:   "<script>unsafe()</script>",
			},
			{
				Number:  2,
				At:      time.Now(),
				Outcome: model.AttemptSucceeded,
			},
		},
	}}

	api := historyAPI{t: t, current: record, history: older, page: 2, through: 8}

	pages, err := NewPages(web.Assets, "/ui", appkitauth.ModeLocal, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "", "test")
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodGet, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=2&through=8", nil)
	request.SetPathValue("id", "018f1234-5678-7000-8000-000000000001")
	response := httptest.NewRecorder()
	InspectBan(api, pages)(response, request)

	require.Equal(t, http.StatusOK, response.Code)

	body := response.Body.String()

	assert.Contains(t, body, "retrying")
	assert.Contains(t, body, `aria-label="Decision summary"`)
	assert.Contains(t, body, `id="current-deliveries"`)
	assert.Contains(t, body, `data-delivery-destination="receiver"`)
	assert.Contains(t, body, `data-kind="revisions"`)
	assert.Contains(t, body, `data-show-history="receiver"`)
	assert.Contains(t, body, `aria-label="Filter history by destination"`)
	assert.NotContains(t, body, `aria-label="Delivery history by revision"`)
	assert.Contains(t, body, `class="attempt-body"`)
	assert.Contains(t, body, "Revision 8")
	assert.Contains(t, body, "Older attempts in this group were omitted")
	assert.Contains(t, body, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=3&amp;through=8#delivery-history")
	assert.Contains(t, body, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=1#delivery-history")
	assert.Contains(t, body, "&lt;script&gt;unsafe()&lt;/script&gt;")
	assert.NotContains(t, body, "<script>unsafe()")
}

func TestDeliveryHistorySnapshots(t *testing.T) {
	t.Parallel()

	t.Run("historical pages cannot replace the current decision or progress", func(t *testing.T) {
		t.Parallel()

		latest := model.Record{
			Decision: model.Decision{
				ID:       "018f1234-5678-7000-8000-000000000001",
				IP:       "203.0.113.11",
				Revision: 11,
			},
			Deliveries: []model.Acknowledgement{
				{
					Destination:     "receiver",
					DesiredRevision: 11,
					Revision:        10,
				},
			},
			CurrentDeliveries: []model.Delivery{
				{
					Destination: "receiver",
					Revision:    11,
					Status:      model.DeliveryRetrying,
				},
			},
		}
		historical := model.Record{
			Decision: model.Decision{
				ID:       "018f1234-5678-7000-8000-000000000001",
				IP:       "203.0.113.8",
				Revision: 8,
			},
			Deliveries: []model.Acknowledgement{
				{
					Destination:     "receiver",
					DesiredRevision: 8,
					Revision:        8,
				},
			},
			DeliveryHistory: []model.Delivery{
				{
					Destination: "receiver",
					Revision:    8,
					Status:      model.DeliveryDelivered,
				},
			},
		}

		api := historyAPI{t: t, current: latest, history: historical, page: 2, through: 8}

		pages, err := NewPages(web.Assets, "", appkitauth.ModeLocal, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "", "test")
		require.NoError(t, err)

		request := httptest.NewRequest(http.MethodGet, "/bans/018f1234-5678-7000-8000-000000000001?delivery-page=2&through=8", nil)
		request.SetPathValue("id", "018f1234-5678-7000-8000-000000000001")
		response := httptest.NewRecorder()

		InspectBan(api, pages)(response, request)

		require.Equal(t, http.StatusOK, response.Code)

		sections := strings.SplitN(response.Body.String(), `id="delivery-history"`, 2)
		require.Len(t, sections, 2)
		assert.Contains(t, sections[0], "203.0.113.11")
		assert.NotContains(t, sections[0], "203.0.113.8")
		assert.Contains(t, sections[0], "retrying")
		assert.NotContains(t, sections[0], ">delivered</span>")
		assert.Contains(t, sections[1], "Revision 8")
		assert.Contains(t, sections[1], ">delivered</span>")
	})

	t.Run("an unpinned older page uses the current revision as its boundary", func(t *testing.T) {
		t.Parallel()

		latest := model.Record{
			Decision: model.Decision{
				ID:       "018f1234-5678-7000-8000-000000000001",
				IP:       "203.0.113.9",
				Revision: 9,
			},
			HistoryNextPage: 2,
		}
		advanced := model.Record{
			Decision: model.Decision{
				ID:       "018f1234-5678-7000-8000-000000000001",
				IP:       "203.0.113.10",
				Revision: 10,
			},
			HistoryPage:     2,
			HistoryNextPage: 3,
			DeliveryHistory: []model.Delivery{
				{
					Destination: "receiver",
					Revision:    8,
					Status:      model.DeliveryDelivered,
				},
			},
		}

		api := historyAPI{t: t, current: latest, history: advanced, page: 2, through: 9}

		pages, err := NewPages(web.Assets, "/ui", appkitauth.ModeLocal, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "", "test")
		require.NoError(t, err)

		request := httptest.NewRequest(http.MethodGet, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=2", nil)
		request.SetPathValue("id", "018f1234-5678-7000-8000-000000000001")
		response := httptest.NewRecorder()

		InspectBan(api, pages)(response, request)

		require.Equal(t, http.StatusOK, response.Code)

		body := response.Body.String()

		assert.Contains(t, body, "203.0.113.9")
		assert.NotContains(t, body, "203.0.113.10")
		assert.Contains(t, body, "Revision 8")
		assert.Contains(t, body, "/ui/bans/018f1234-5678-7000-8000-000000000001?delivery-page=3&amp;through=9#delivery-history")
	})
}

func TestDeliveryHistoryWithoutAcknowledgements(t *testing.T) {
	t.Parallel()

	record := model.Record{
		Decision: model.Decision{
			ID:       "018f1234-5678-7000-8000-000000000001",
			Revision: 3,
		},
		CurrentDeliveries: []model.Delivery{
			{
				Destination: "retrying",
				Revision:    3,
				Status:      model.DeliveryRetrying,
			},
			{
				Destination: "exhausted",
				Revision:    3,
				Status:      model.DeliveryExhausted,
			},
		},
	}

	api := historyAPI{t: t, current: record, history: record, page: 1, through: 3}

	pages, err := NewPages(web.Assets, "", appkitauth.ModeLocal, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "", "test")
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodGet, "/bans/018f1234-5678-7000-8000-000000000001", nil)
	request.SetPathValue("id", "018f1234-5678-7000-8000-000000000001")
	response := httptest.NewRecorder()

	InspectBan(api, pages)(response, request)

	require.Equal(t, http.StatusOK, response.Code)

	sections := strings.SplitN(response.Body.String(), `id="delivery-history"`, 2)
	require.Len(t, sections, 2)
	assert.Contains(t, sections[0], `data-delivery-destination="retrying"`)
	assert.Contains(t, sections[0], `data-delivery-destination="exhausted"`)
	assert.Contains(t, sections[0], "retrying")
	assert.Contains(t, sections[0], "exhausted")
	assert.Contains(t, sections[0], "—")
	assert.NotContains(t, sections[0], "No delivery status available")
}

func TestLatestDeliveryStatus(t *testing.T) {
	t.Parallel()

	progress := func(t *testing.T, ack model.Acknowledgement, revision int64, deliveries []model.Delivery) deliveryStatusView {
		t.Helper()
		ack.DesiredRevision = revision
		views := currentDeliveryViews(model.Record{
			Deliveries:        []model.Acknowledgement{ack},
			CurrentDeliveries: deliveries,
		})
		require.Len(t, views, 1)
		return views[0].Progress
	}

	t.Run("older history cannot describe current status", func(t *testing.T) {
		t.Parallel()

		status := progress(t, model.Acknowledgement{
			Destination: "a",
			Revision:    1,
		}, 2,
			[]model.Delivery{{
				Destination: "a",
				Revision:    1,
				Status:      model.DeliveryDelivered,
			}})

		assert.False(t, status.Known)
		assert.Empty(t, status.Status)
	})

	t.Run("current acknowledgement confirms delivery", func(t *testing.T) {
		t.Parallel()

		status := progress(t, model.Acknowledgement{Revision: 2}, 2, nil)

		assert.True(t, status.Known)
		assert.Equal(t, model.DeliveryDelivered, status.Status)
	})

	t.Run("current history preserves its enum", func(t *testing.T) {
		t.Parallel()

		status := progress(t, model.Acknowledgement{
			Destination: "a",
			Revision:    1,
		}, 2,
			[]model.Delivery{{
				Destination: "a",
				Revision:    2,
				Status:      model.DeliveryRetrying,
			}})

		assert.True(t, status.Known)
		assert.Equal(t, model.DeliveryRetrying, status.Status)
	})

	t.Run("unknown backend status is not treated as known", func(t *testing.T) {
		t.Parallel()

		status := progress(t, model.Acknowledgement{Destination: "a"}, 2,
			[]model.Delivery{{
				Destination: "a",
				Revision:    2,
				Status:      model.DeliveryStatus("future"),
			}})

		assert.False(t, status.Known)
	})

	t.Run("missing acknowledgement does not imply delivered revision zero", func(t *testing.T) {
		t.Parallel()

		status := progress(t, model.Acknowledgement{Destination: "a"}, 0, nil)

		assert.False(t, status.Known)
	})

	t.Run("reversing attempts preserves API data", func(t *testing.T) {
		t.Parallel()

		attempts := []model.DeliveryAttempt{{Number: 1}, {Number: 2}}

		assert.EqualValues(t, 2, newestAttempts(attempts)[0].Number)
		assert.EqualValues(t, 1, attempts[0].Number)
	})
}

func TestCurrentDeliveryViews(t *testing.T) {
	t.Parallel()

	t.Run("returns a non-nil empty slice without deliveries", func(t *testing.T) {
		t.Parallel()

		views := currentDeliveryViews(model.Record{})

		assert.NotNil(t, views)
		assert.Empty(t, views)
	})

	t.Run("includes current progress without a prior acknowledgement", func(t *testing.T) {
		t.Parallel()

		record := model.Record{
			Decision: model.Decision{Revision: 3},
			CurrentDeliveries: []model.Delivery{
				{
					Destination: "retrying",
					Revision:    3,
					Status:      model.DeliveryRetrying,
				},
				{
					Destination: "exhausted",
					Revision:    3,
					Status:      model.DeliveryExhausted,
				},
			},
		}

		views := currentDeliveryViews(record)

		require.Len(t, views, 2)
		assert.Equal(t, "exhausted", views[0].Destination)
		assert.False(t, views[0].HasAcknowledgement)
		assert.Equal(t, model.DeliveryExhausted, views[0].Progress.Status)
		assert.True(t, views[0].Progress.Known)
		assert.Equal(t, "retrying", views[1].Destination)
		assert.False(t, views[1].HasAcknowledgement)
		assert.Equal(t, model.DeliveryRetrying, views[1].Progress.Status)
		assert.True(t, views[1].Progress.Known)
	})

	t.Run("combines acknowledged and unacknowledged destinations without duplicates", func(t *testing.T) {
		t.Parallel()

		record := model.Record{
			Decision: model.Decision{Revision: 3},
			Deliveries: []model.Acknowledgement{
				{
					Destination:     "acknowledged",
					DesiredRevision: 3,
					Revision:        3,
				},
				{
					Destination:     "retrying",
					DesiredRevision: 3,
					Revision:        2,
				},
			},
			CurrentDeliveries: []model.Delivery{
				{
					Destination: "retrying",
					Revision:    3,
					Status:      model.DeliveryRetrying,
				},
				{
					Destination: "unacknowledged",
					Revision:    3,
					Status:      model.DeliveryExhausted,
				},
			},
		}

		views := currentDeliveryViews(record)

		require.Len(t, views, 3)
		assert.Equal(t, "acknowledged", views[0].Destination)
		assert.EqualValues(t, 3, views[0].AcknowledgedRevision)
		assert.Equal(t, model.DeliveryDelivered, views[0].Progress.Status)
		assert.Equal(t, "retrying", views[1].Destination)
		assert.EqualValues(t, 2, views[1].AcknowledgedRevision)
		assert.Equal(t, model.DeliveryRetrying, views[1].Progress.Status)
		assert.Equal(t, "unacknowledged", views[2].Destination)
		assert.False(t, views[2].HasAcknowledgement)
	})

	t.Run("delivered release retains acknowledged revision after its queue row is removed", func(t *testing.T) {
		t.Parallel()

		record := model.Record{
			Decision: model.Decision{Revision: 4},
			CurrentDeliveries: []model.Delivery{
				{
					Destination: "released",
					Revision:    4,
					Status:      model.DeliveryDelivered,
				},
			},
		}

		views := currentDeliveryViews(record)

		require.Len(t, views, 1)
		assert.True(t, views[0].HasAcknowledgement)
		assert.Equal(t, int64(4), views[0].AcknowledgedRevision)
		assert.Equal(t, model.DeliveryDelivered, views[0].Progress.Status)
	})

	t.Run("current destinations may have different revisions", func(t *testing.T) {
		t.Parallel()

		record := model.Record{
			Decision: model.Decision{Revision: 3},
			Deliveries: []model.Acknowledgement{
				{
					Destination:     "known",
					DesiredRevision: 3,
					Revision:        2,
				},
			},
			CurrentDeliveries: []model.Delivery{
				{
					Destination: "old",
					Revision:    2,
					Status:      model.DeliveryDelivered,
				},
			},
		}

		views := currentDeliveryViews(record)

		require.Len(t, views, 2)
		assert.Equal(t, "known", views[0].Destination)
		assert.False(t, views[0].Progress.Known)
		assert.Equal(t, "old", views[1].Destination)
		assert.EqualValues(t, 2, views[1].DesiredRevision)
		assert.Equal(t, model.DeliveryDelivered, views[1].Progress.Status)
	})
}

// missingHistoryAPI fails a paged request after successfully returning current state.
type missingHistoryAPI struct {
	// API embeds unused operations for this focused endpoint test.
	API
}

// Get returns current state so history retrieval can be tested independently.
func (missingHistoryAPI) GetBan(context.Context, string) (model.BanDetails, error) {
	return model.BanDetails{}, nil
}

// GetPageThroughRevision simulates an unavailable history backend.
func (missingHistoryAPI) GetPageThroughRevision(context.Context, string, int, int64) (model.Record, error) {
	return model.Record{}, &client.Error{
		Code:    http.StatusServiceUnavailable,
		Message: "private failure",
	}
}

func TestHistoryFailure(t *testing.T) {
	t.Parallel()

	pages, err := NewPages(web.Assets, "", appkitauth.ModeLocal, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "", "test")
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodGet, "/bans/018f1234-5678-7000-8000-000000000001?delivery-page=2", nil)
	request.SetPathValue("id", "018f1234-5678-7000-8000-000000000001")
	response := httptest.NewRecorder()
	InspectBan(missingHistoryAPI{}, pages)(response, request)

	assert.Equal(t, http.StatusServiceUnavailable, response.Code)
	assert.Contains(t, response.Body.String(), "currently unavailable")
	assert.NotContains(t, response.Body.String(), "private failure")
}

func TestCurrentDeliveryViewsIndependentOfHistoryPage(t *testing.T) {
	t.Parallel()

	t.Run("includes an unacknowledged destination outside the paginated timeline", func(t *testing.T) {
		t.Parallel()

		record := model.Record{
			Decision: model.Decision{Revision: 3},
			CurrentDeliveries: []model.Delivery{
				{
					Destination: "first",
					Revision:    3,
					Status:      model.DeliveryDelivered,
				},
				{
					Destination: "last",
					Revision:    3,
					Status:      model.DeliveryExhausted,
				},
			},
			DeliveryHistory: []model.Delivery{
				{
					Destination: "first",
					Revision:    3,
					Status:      model.DeliveryDelivered,
				},
			},
		}

		views := currentDeliveryViews(record)

		require.Len(t, views, 2)
		assert.Equal(t, "last", views[1].Destination)
		assert.Equal(t, model.DeliveryExhausted, views[1].Progress.Status)
		assert.False(t, views[1].HasAcknowledgement)
	})
}

func TestIndependentDecisionPages(t *testing.T) {
	t.Parallel()

	const id = "018f1234-5678-7000-8000-000000000001"
	history := historyView("/ui", id, 3, 9, 4, 2, nil, nil)
	assert.Contains(t, history.Next, "?delivery-page=4&page=2&through=9#delivery-history")

	req := httptest.NewRequest(http.MethodGet, "/ui/bans/"+id+"?delivery-page=3&page=2&through=9", nil)
	ban := &model.BanDetails{}
	ban.Decision.ID = id
	feed, err := readActivity(req, historyAPI{}, "/ui", ban, 2)
	require.NoError(t, err)
	assert.Contains(t, feed.Pages.Previous, "?delivery-page=3&page=1&through=9#activity")
}

func TestCurrentDeliveryAttempts(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	current := currentDeliveryViews(model.Record{CurrentDeliveries: []model.Delivery{
		{Destination: "edge", Revision: 3, Status: model.DeliveryDelivered},
	}})
	entry := model.Delivery{
		Destination: "edge", Revision: 2, Status: model.DeliveryDelivered,
		Attempts: []model.DeliveryAttempt{{Number: 7, At: now}},
	}

	t.Run("older revisions cannot populate current progress", func(t *testing.T) {
		view := historyView("/ui", "id", 2, 2, 0, 1, current, []model.Delivery{entry})
		assert.Nil(t, view.Current[0].Attempts)
		assert.Nil(t, view.Current[0].LastAttempt)
	})

	t.Run("truncated attempts retain the latest attempt number", func(t *testing.T) {
		latest := entry
		latest.Revision = 3
		latest.AttemptsTruncated = true
		view := historyView("/ui", "id", 1, 3, 0, 1, current, []model.Delivery{latest})
		require.NotNil(t, view.Current[0].Attempts)
		assert.EqualValues(t, 7, *view.Current[0].Attempts)
		assert.Equal(t, &now, view.Current[0].LastAttempt)
	})
}
