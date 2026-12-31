package endpoint

import (
	"net/http"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// InspectBan reads current state once and pins historical attempts to a revision.
func InspectBan(api banInspector, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		page, through, activityPage, err := parseHistoryQuery(r.URL.RawQuery)
		if err != nil || !validID(id) {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid decision or page.")
			return
		}

		latest, err := api.GetBan(r.Context(), id)
		if err != nil {
			pages.fail(r, w, err)
			return
		}

		if through == 0 {
			through = latest.Decision.Revision
		}

		history, err := api.GetPageThroughRevision(r.Context(), id, page, through)
		if err != nil {
			pages.fail(r, w, err)
			return
		}

		catalog, err := api.Destinations(r.Context())
		if err != nil {
			pages.fail(r, w, err)
			return
		}

		feed, err := readActivity(r, api, pages.prefix, &latest, max(1, activityPage))
		if err != nil {
			pages.logger.Warn("decision activity unavailable", "error", err)
		}

		view := banDetailView{
			activityView:    feed,
			FeedUnavailable: err != nil,
			Ban:             latest,
			BanTargets:      releaseChoices(catalog, latest.Sources),
			NotifyTargets:   choices(catalog, "notification", catalog.Defaults.Notify),
			History: historyView(
				pages.prefix, id, page, through, history.HistoryNextPage, activityPage,
				currentDeliveryViews(latest.Record), history.DeliveryHistory,
			),
		}

		view.describeAttempts()

		if latest.Decision.State == model.DecisionUnbanned && !catalog.ObserveOnly {
			view.BanTargets = choices(catalog, "enforcement", catalog.Defaults.Destinations)
			view.CanBan = len(view.BanTargets) > 0
		}

		pages.render(r, w, http.StatusOK, pageData{
			Title:   "Ban details",
			Page:    "detail",
			User:    currentUser(r).Name,
			Content: view,
		})
	}
}

// describeAttempts links attempts to their exact delivery revision on this page.
func (v *banDetailView) describeAttempts() {
	revisions := make(map[int64]map[string]model.Delivery, len(v.History.Rows))
	for _, row := range v.History.Rows {
		revisions[row.Number] = row.Deliveries
	}
	for _, day := range v.Days {
		for i := range day.Entries {
			entry := &day.Entries[i]
			entry.describeAttempt(revisions[entry.Revision])
		}
	}
}

// describeAttempt labels a grouped attempt only when every destination agrees.
func (e *reviewEntry) describeAttempt(deliveries map[string]model.Delivery) {
	if e.Kind != model.TimelineAttempt {
		return
	}

	first, ok := deliveries[e.Destination]
	if !ok {
		return
	}
	for _, name := range e.Names {
		other, ok := deliveries[name]
		if !ok || other.DesiredState != first.DesiredState || other.SupersededByRevision != first.SupersededByRevision {
			return
		}
	}

	e.DeliveryState = first.DesiredState
	e.ReplacedBy = first.SupersededByRevision
}
