package endpoint

import (
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// Deliveries shows current revision progress across all destinations and decisions.
func Deliveries(api deliveryReader, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter, values, err := parseDeliveryFilter(r.URL.RawQuery)
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, err.Error())
			return
		}

		list, err := api.ListDeliveries(r.Context(), filter)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		health, healthErr := api.DeliveryHealth(r.Context())
		if healthErr != nil {
			pages.logger.Warn("delivery health unavailable", "error", healthErr)
		}

		notice := ""
		if values.Get("notice") == "retry-queued" {
			notice = "Delivery retry queued. Refresh to check its outcome."
		}

		pages.render(r, w, http.StatusOK, pageData{
			Notice: notice,
			Title:  "Enforcement",
			Page:   "deliveries",
			User:   currentUser(r).Name,
			Content: deliveriesView{
				Destinations:      deliveryDestinations(health, list, filter.Destination),
				HealthUnavailable: healthErr != nil,
				DeliveryList:      list,
				Overview:          overviewLinks(pages.prefix, "/deliveries", filter.Page, list.NextPage, values, 0),
			},
		})
	}
}

// deliveryDestinations keeps the dropdown usable during a health query failure.
func deliveryDestinations(health []model.DestinationHealth, list model.DeliveryOverviewPage, selected string) []string {
	names := make(map[string]struct{})
	for _, row := range health {
		names[row.Destination] = struct{}{}
	}
	for _, row := range list.Items {
		names[row.Destination] = struct{}{}
	}
	names[selected] = struct{}{}
	delete(names, "")
	return slices.Sorted(maps.Keys(names))
}

// parseDeliveryFilter keeps API filters and navigation links in sync.
func parseDeliveryFilter(raw string) (client.DeliveryFilter, url.Values, error) {
	values, page, err := parseOverviewQuery(raw, overviewStatusParam, overviewDestinationParam, "notice")
	if err != nil {
		return client.DeliveryFilter{}, nil, errors.New("invalid delivery filters")
	}

	destination := strings.TrimSpace(values.Get(overviewDestinationParam))
	if destination != "" && !validDestination(destination) {
		return client.DeliveryFilter{}, nil, errors.New("invalid destination filter")
	}

	status := model.DeliveryStatus(values.Get(overviewStatusParam))
	if status != "" && !status.Current() {
		return client.DeliveryFilter{}, nil, errors.New("invalid delivery status")
	}

	if values.Has(overviewDestinationParam) {
		values.Set(overviewDestinationParam, destination)
	}

	return client.DeliveryFilter{Page: page, Status: status, Destination: destination}, values, nil
}
