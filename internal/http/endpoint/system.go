package endpoint

import (
	"net/http"
	"net/url"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// System shows worker activity and the last run of each scheduled task.
func System(api systemReader, pages *Pages) http.HandlerFunc {
	return systemPage(api, pages, "system")
}

// Maintenance shows schedules, retention and manual task controls.
func Maintenance(api systemReader, pages *Pages) http.HandlerFunc {
	return systemPage(api, pages, "maintenance")
}

// systemPage reads one consistent worker and scheduler snapshot.
func systemPage(api systemReader, pages *Pages, page string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		values, _, err := parseOverviewQuery(r.URL.RawQuery, "done")
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid system page.")
			return
		}

		status, err := api.SystemStatus(r.Context())
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		pages.render(r, w, http.StatusOK, pageData{
			Title:   "System",
			Page:    page,
			Notice:  maintenanceNotice(values.Get("done")),
			User:    currentUser(r).Name,
			Content: status,
		})
	}
}

// DeliveryOverview keeps queue totals independent of destination pagination.
func DeliveryOverview(api systemReader, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		values, _, err := parseOverviewQuery(r.URL.RawQuery)
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid delivery overview page.")
			return
		}

		status, err := api.SystemStatus(r.Context())
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}
		view := deliveryOverview(status, values, pages.prefix)

		pages.render(r, w, http.StatusOK, pageData{
			Title:   "Deliveries",
			Page:    "delivery-overview",
			User:    currentUser(r).Name,
			Content: view,
		})
	}
}

// deliveryOverview totals all current revisions before selecting the visible destinations.
func deliveryOverview(status model.SystemStatus, values url.Values, prefix string) deliveryOverviewView {
	rows, nav := listPage(status.Destinations, values, overviewPageParam, prefix+"/deliveries/overview")
	view := deliveryOverviewView{
		Workers:        status.Workers,
		DeliveryHealth: rows,
		Overview:       overviewNavigation{pagination: nav},
	}
	for _, row := range status.Destinations {
		view.Delivered += row.Delivered
		view.ExhaustedUnbans += row.ExhaustedUnbans
	}
	return view
}
