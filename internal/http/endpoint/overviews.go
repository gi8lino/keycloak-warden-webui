package endpoint

import (
	"errors"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
)

const (
	// overviewPageParam names the one-based overview page selector.
	overviewPageParam = "page"
	// overviewIPParam names the address filter.
	overviewIPParam = "ip"
	// overviewStateParam names the desired decision state filter.
	overviewStateParam = "state"
	// overviewStatusParam names the delivery status filter.
	overviewStatusParam = "status"
	// overviewDestinationParam names the destination filter.
	overviewDestinationParam = "destination"
	// overviewThroughParam pins history to a stable sequence.
	overviewThroughParam = "through-sequence"
)

// overviewNavigation supplies bounded, prefix-aware pagination and active filters.
type overviewNavigation struct {
	// Page identifies the selected one-based listing page.
	Page int
	// Previous is the link to the next newer page.
	Previous string
	// Next is the link to the next older page.
	Next string
	// Refresh reloads the first page using the same filters.
	Refresh string
	// IP is the current exact-IP filter.
	IP string
	// State is the current desired-state filter.
	State string
	// Status is the current delivery-status filter.
	Status string
	// Destination is the current provider filter.
	Destination string
}

// parseOverviewQuery accepts only single-valued supported filters.
func parseOverviewQuery(raw string, allowed ...string) (url.Values, int, error) {
	values, err := parseQueryParams(raw, append([]string{overviewPageParam}, allowed...)...)
	if err != nil {
		return nil, 0, err
	}

	page := 1
	if entries, exists := values[overviewPageParam]; exists {
		page, err = strconv.Atoi(entries[0])
		if err != nil || page < 1 {
			return nil, 0, errors.New("invalid page")
		}
	}

	return values, page, nil
}

// overviewLinks preserves the selected filters across numbered pages.
func overviewLinks(prefix, path string, page, next int, filters url.Values, through int64) overviewNavigation {
	view := overviewNavigation{
		Page:        page,
		IP:          filters.Get(overviewIPParam),
		State:       filters.Get(overviewStateParam),
		Status:      filters.Get(overviewStatusParam),
		Destination: filters.Get(overviewDestinationParam),
	}

	link := func(page int, sequence int64) string {
		query := url.Values{}
		maps.Copy(query, filters)
		query.Del("notice")
		query.Del(overviewThroughParam)
		query.Set(overviewPageParam, strconv.Itoa(page))

		if sequence > 0 && path == "/ban-history" {
			query.Set(overviewThroughParam, strconv.FormatInt(sequence, 10))
		}

		return prefix + path + "?" + query.Encode()
	}

	// Refresh starts a new snapshot. Page navigation keeps the current one.
	view.Refresh = link(1, 0)

	if page > 1 {
		view.Previous = link(page-1, through)
	}

	if next > 0 {
		view.Next = link(next, through)
	}

	return view
}

// parseHistorySequence treats an omitted sequence as a request for a fresh snapshot.
func parseHistorySequence(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}

	sequence, err := strconv.ParseInt(value, 10, 64)
	if err != nil || sequence < 1 {
		return 0, errors.New("invalid history sequence")
	}

	return sequence, nil
}

// BanHistory shows immutable ban/release revision events, including released decisions.
func BanHistory(api API, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		values, page, err := parseOverviewQuery(r.URL.RawQuery, overviewIPParam, overviewStateParam, overviewThroughParam)
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid ban history filters.")
			return
		}

		ip, err := normalizeIPFilter(values.Get(overviewIPParam))
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid IP address filter.")
			return
		}

		state := model.DecisionState(values.Get(overviewStateParam))
		if state != "" && !state.Valid() {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid decision state.")
			return
		}

		through, err := parseHistorySequence(values.Get(overviewThroughParam))
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid history sequence.")
			return
		}

		if values.Has(overviewIPParam) {
			values.Set(overviewIPParam, ip)
		}

		list, err := api.ListDecisionHistory(r.Context(), client.RevisionFilter{
			Page:            page,
			IP:              ip,
			State:           state,
			ThroughSequence: through,
		})
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		pages.render(r, w, http.StatusOK, pageData{
			Title: "Ban history",
			Page:  "ban-history",
			User:  currentUser(r).Name,
			Content: banHistoryView{
				Revisions: list,
				Overview:  overviewLinks(pages.prefix, "/ban-history", page, list.NextPage, values, list.ThroughSequence),
			},
		})
	}
}

// Deliveries shows current revision progress across all destinations and decisions.
func Deliveries(api API, pages *Pages) http.HandlerFunc {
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
				DeliveryHealth:    health,
				HealthUnavailable: healthErr != nil,
				DeliveryList:      list,
				Overview:          overviewLinks(pages.prefix, "/deliveries", filter.Page, list.NextPage, values, 0),
			},
		})
	}
}

// parseDeliveryFilter keeps API filters and navigation links in sync.
func parseDeliveryFilter(raw string) (client.DeliveryFilter, url.Values, error) {
	values, page, err := parseOverviewQuery(raw, overviewStatusParam, overviewDestinationParam, "notice")
	if err != nil {
		return client.DeliveryFilter{}, nil, errors.New("Invalid delivery filters.")
	}

	destination := strings.TrimSpace(values.Get(overviewDestinationParam))
	if destination != "" && !validDestination(destination) {
		return client.DeliveryFilter{}, nil, errors.New("Invalid destination filter.")
	}

	status := model.DeliveryStatus(values.Get(overviewStatusParam))
	if status != "" && !status.Current() {
		return client.DeliveryFilter{}, nil, errors.New("Invalid delivery status.")
	}

	if values.Has(overviewDestinationParam) {
		values.Set(overviewDestinationParam, destination)
	}

	return client.DeliveryFilter{Page: page, Status: status, Destination: destination}, values, nil
}

// normalizeIPFilter accepts an optional unicast address and canonicalizes mapped IPv4.
func normalizeIPFilter(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}

	address, err := netip.ParseAddr(value)
	if err != nil || address.Zone() != "" {
		return "", errors.New("invalid IP address filter")
	}

	// Validate the underlying IPv4 address rather than its IPv6 encoding.
	address = address.Unmap()
	if address.IsMulticast() || address.IsUnspecified() {
		return "", errors.New("invalid IP address filter")
	}

	return address.String(), nil
}
