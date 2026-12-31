package endpoint

import (
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
)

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
func BanHistory(api revisionReader, pages *Pages) http.HandlerFunc {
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
