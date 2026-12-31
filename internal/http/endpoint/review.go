package endpoint

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// reviewReader retrieves the selected record and its timeline together.
type reviewReader interface {
	// Destinations loads routing choices for manual ban actions.
	Destinations(context.Context) (model.DestinationCatalog, error)
	// Review loads one record and the requested timeline page.
	Review(context.Context, string, int) (model.Review, error)
}

// reviewView presents one snapshot with navigation through older events.
type reviewView struct {
	// Review carries the selected record and its Warden timeline.
	model.Review
	// Targets combines current delivery progress and acknowledgements.
	Targets []deliveryDestinationView
	// Pages retains the selected record while moving through its timeline.
	Pages pagination
	// Days groups the current page by UTC date.
	Days []reviewDay
	// BanTargets lists available enforcement choices for this action.
	BanTargets []destinationChoice
	// NotifyTargets carries the configured notification defaults.
	NotifyTargets []destinationChoice
	// Action labels the available manual operation.
	Action string
}

// Review renders the same content for modal and direct navigation.
func Review(api reviewReader, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		_, page, err := parseOverviewQuery(r.URL.RawQuery)
		if err != nil || !validID(id) {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid record or page.")
			return
		}

		result, err := api.Review(r.Context(), id, page)
		if err != nil {
			pages.fail(r, w, err)
			return
		}

		view := reviewView{Review: result}
		switch {
		case result.Ban != nil:
			view.Targets = currentDeliveryViews(result.Ban.Record)
			catalog, err := api.Destinations(r.Context())
			if err != nil {
				pages.fail(r, w, err)
				return
			}
			view.configureActions(catalog)
		case result.Recorded == nil:
			pages.Problem(r, w, http.StatusBadGateway, "Warden returned an empty record.")
			return
		}
		view.Days = reviewHistory(result)
		view.Pages = pageLinks(page, result.Timeline.NextPage, func(n int) string {
			return pages.prefix + "/reviews/" + id + "?page=" + strconv.Itoa(n)
		})
		pages.render(r, w, http.StatusOK, pageData{Title: "Ban review", Page: "review", User: currentUser(r).Name, Content: view})
	}
}

// configureActions limits release choices to destinations with active sources.
func (v *reviewView) configureActions(catalog model.DestinationCatalog) {
	v.NotifyTargets = choices(catalog, "notification", catalog.Defaults.Notify)
	if v.Ban.State == "active" {
		v.Action = "Release ban"
		v.BanTargets = releaseChoices(catalog, v.Ban.Sources)
		return
	}
	v.BanTargets = choices(catalog, "enforcement", catalog.Defaults.Destinations)
	if !catalog.ObserveOnly && len(v.BanTargets) > 0 {
		v.Action = "Ban again"
	}
}

// finishBanAction lets the open review refresh without following a page redirect.
func finishBanAction(pages *Pages, w http.ResponseWriter, r *http.Request, location string) {
	if r.Header.Get("X-Warden-Review") == "1" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	pages.redirect(w, r, location)
}
