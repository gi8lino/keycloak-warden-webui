package endpoint

import (
	"net/http"
	"net/url"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// activityView represents a global feed or the activity for one decision.
type activityView struct {
	// Days groups related events on the current page by UTC date.
	Days []reviewDay
	// Pages keeps page links scoped to this feed.
	Pages pagination
}

// readActivity binds numbered links to the global page or the inline decision feed.
func readActivity(r *http.Request, api activityReader, prefix string, ban *model.BanDetails, page int) (activityView, error) {
	var id string
	if ban != nil {
		id = ban.Decision.ID
	}

	result, err := api.Activity(r.Context(), id, page)
	if err != nil {
		return activityView{}, err
	}

	path := "/activity"
	if id != "" {
		path = "/bans/" + url.PathEscape(id)
	}

	// Keep the delivery page and its revision fence while browsing activity.
	filters := r.URL.Query()
	filters.Del(overviewPageParam)

	nav := overviewLinks(prefix, path, page, result.NextPage, filters, 0)
	if id != "" {
		for _, link := range []*string{&nav.First, &nav.Previous, &nav.Next, &nav.Refresh} {
			if *link != "" {
				*link += "#activity"
			}
		}
	}

	return activityView{
		Days:  reviewHistory(model.Review{Ban: ban, Timeline: result}),
		Pages: nav.pagination,
	}, nil
}

// Activity renders the global investigation feed.
func Activity(api activityReader, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, page, err := parseOverviewQuery(r.URL.RawQuery)
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid activity page.")
			return
		}

		view, err := readActivity(r, api, pages.prefix, nil, page)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		pages.render(r, w, http.StatusOK, pageData{
			Title:   "Activity",
			Page:    "activity",
			User:    currentUser(r).Name,
			Content: view,
		})
	}
}
