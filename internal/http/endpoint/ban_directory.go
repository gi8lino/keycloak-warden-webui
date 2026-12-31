package endpoint

import (
	"net/http"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// directoryView holds server-filtered bans and their current selectors.
type directoryView struct {
	// Filter reflects the submitted query.
	Filter model.BanFilter
	// Items contains one row per decision.
	Items []model.BanSummary
	// Overview preserves all selectors when paging.
	Overview overviewNavigation
}

// BanDirectory renders one server-filtered page of decisions.
func BanDirectory(api banDirectory, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, page, err := parseOverviewQuery(r.URL.RawQuery, "q", "state", "source", "destination", "enforcement", "notice")
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid ban filters.")
			return
		}

		filter := model.BanFilter{
			Page:        page,
			State:       v.Get("state"),
			Search:      v.Get("q"),
			Source:      v.Get("source"),
			Destination: v.Get("destination"),
			Enforcement: v.Get("enforcement"),
		}

		if filter.State == "" {
			filter.State = "overview"
		}

		result, err := api.ListBans(r.Context(), filter)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		catalog, err := api.Destinations(r.Context())
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		view := dashboardView{
			Directory: directoryView{
				Items:    result.Items,
				Filter:   filter,
				Overview: overviewLinks(pages.prefix, "/", page, result.NextPage, v, 0),
			},
			BanTargets:    choices(catalog, "enforcement", catalog.Defaults.Destinations),
			NotifyTargets: choices(catalog, "notification", catalog.Defaults.Notify),
			ObserveOnly:   catalog.ObserveOnly,
		}

		pages.render(r, w, http.StatusOK, pageData{
			Title:   "Bans",
			Page:    "dashboard",
			User:    currentUser(r).Name,
			Notice:  banNotice(v.Get("notice")),
			Content: view,
		})
	}
}

// banNotice maps a successful mutation to a short confirmation.
func banNotice(value string) string {
	switch value {
	case "ban-created":
		return "Manual ban recorded."
	case "released":
		return "Ban sources released."
	}

	return ""
}
