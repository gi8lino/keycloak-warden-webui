package endpoint

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
)

const (
	// maxIPBytes bounds the submitted IP address.
	maxIPBytes = 64
	// maxDurationBytes bounds the duration expression.
	maxDurationBytes = 32
	// maxReasonBytes bounds the audit reason.
	maxReasonBytes = 512
)

// Dashboard displays the currently effective bans and operator actions.
func Dashboard(api API, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := currentUser(r)

		values, after, err := parseActiveBanQuery(r.URL.RawQuery)
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid active-ban page.")
			return
		}

		bans, err := api.ListActivePage(r.Context(), after)
		if err != nil {
			pages.fail(r, w, user, err)
			return
		}

		catalog, err := api.Destinations(r.Context())
		if err != nil {
			pages.fail(r, w, user, err)
			return
		}

		notices := map[string]string{
			"ban-created": "Manual ban recorded.",
			"released":    "Ban sources released.",
		}

		cursor := cursorLinks(pages.prefix, "/", "after-ip", bans.NextAfterIP, values)
		cursor.NextLabel = "Next page"

		pages.render(r, w, http.StatusOK, pageData{
			Title:  "Active bans",
			Page:   "dashboard",
			User:   user.Name,
			Notice: notices[values.Get("notice")],
			Content: dashboardView{
				Bans:          bans.Items,
				Cursor:        cursor,
				BanTargets:    choices(catalog, "enforcement", catalog.Defaults.Destinations),
				NotifyTargets: choices(catalog, "notification", catalog.Defaults.Notify),
				ObserveOnly:   catalog.ObserveOnly,
			},
		})
	}
}

// BanDetails displays the decision, its sources, and destination acknowledgements.
func BanDetails(api API, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validID(id) {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid decision ID.")
			return
		}

		page, through, err := parseHistoryQuery(r.URL.RawQuery)
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid delivery history page.")
			return
		}

		user := currentUser(r)

		latest, err := api.Get(r.Context(), id)
		if err != nil {
			pages.fail(r, w, user, err)
			return
		}

		history, through, err := loadBanHistory(r.Context(), api, latest, id, page, through)
		if err != nil {
			pages.fail(r, w, user, err)
			return
		}

		catalog, err := api.Destinations(r.Context())
		if err != nil {
			pages.fail(r, w, user, err)
			return
		}

		pages.render(r, w, http.StatusOK, pageData{
			Title: "Decision details",
			Page:  "detail",
			User:  user.Name,
			Content: banDetailView{
				BanTargets:    releaseChoices(catalog, latest.Sources),
				NotifyTargets: choices(catalog, "notification", catalog.Defaults.Notify),
				Ban:           latest,
				History: historyView(
					pages.prefix,
					id,
					page,
					through,
					history.HistoryNextPage,
					currentDeliveryViews(latest),
					history.DeliveryHistory,
				),
			},
		})
	}
}

// releaseChoices returns only configured enforcement destinations with active sources.
func releaseChoices(catalog model.DestinationCatalog, sources []model.Source) []destinationChoice {
	active := make([]string, 0, len(sources))
	for _, source := range sources {
		if !slices.Contains(active, source.Destination) {
			active = append(active, source.Destination)
		}
	}

	releaseTargets := make([]destinationChoice, 0, len(active))
	for _, target := range choices(catalog, "enforcement", active) {
		if target.Selected {
			releaseTargets = append(releaseTargets, target)
		}
	}

	return releaseTargets
}

// CreateBan validates the browser form and creates a manual ban through Warden.
func CreateBan(api API, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := parseForm(w, r); err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid ban form.")
			return
		}

		ip := strings.TrimSpace(r.PostForm.Get("ip"))
		duration := strings.TrimSpace(r.PostForm.Get("duration"))
		reason := strings.TrimSpace(r.PostForm.Get("reason"))
		if !validBanFields(ip, duration, reason) {
			pages.Problem(r, w, http.StatusBadRequest, "IP, duration, and reason are required.")
			return
		}

		parsedDuration, err := time.ParseDuration(duration)
		if err != nil || parsedDuration <= 0 {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid ban duration.")
			return
		}

		routing := formRouting(r, false)
		if len(routing.Destinations) == 0 {
			pages.Problem(r, w, http.StatusBadRequest, "Select at least one enforcement destination.")
			return
		}

		err = pages.auditAction(r, actionBan, func() error {
			_, err := api.Ban(r.Context(), client.ManualBanRequest{
				ManualRouting: routing,
				IP:            ip,
				Duration:      parsedDuration,
				Reason:        reason,
			})
			return err
		}, "ip_address", ip)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		pages.redirect(w, r, "/?notice=ban-created")
	}
}

// ReleaseBan releases all or selected active sources of an existing Warden decision.
func ReleaseBan(api API, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validID(id) {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid decision ID.")
			return
		}

		if err := parseForm(w, r); err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid release form.")
			return
		}

		scope := r.PostForm.Get("scope")
		routing := formRouting(r, true)
		if !validReleaseSelection(scope, routing.Destinations) {
			pages.Problem(r, w, http.StatusBadRequest, "Select a release scope and at least one destination for a scoped release.")
			return
		}

		err := pages.auditAction(r, actionUnban, func() error {
			_, err := api.Unban(r.Context(), id, routing)
			return err
		}, "decision_id", id)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		pages.redirect(w, r, "/?notice=released")
	}
}

// parseActiveBanQuery validates the exclusive IP cursor and optional notice.
func parseActiveBanQuery(raw string) (url.Values, string, error) {
	values, err := parseQueryParams(raw, "after-ip", "notice")
	if err != nil {
		return nil, "", err
	}

	// An omitted cursor requests the first page.
	entries, exists := values["after-ip"]
	if !exists {
		return values, "", nil
	}

	// A supplied cursor must be a nonempty, canonical IP address.
	after := entries[0]

	canonical, err := normalizeIPFilter(after)
	if err != nil || canonical == "" || canonical != after {
		return nil, "", errors.New("invalid active-ban cursor")
	}

	return values, after, nil
}

// validBanFields requires bounded, nonempty values before parsing or contacting Warden.
func validBanFields(ip, duration, reason string) bool {
	return ip != "" && len(ip) <= maxIPBytes &&
		duration != "" && len(duration) <= maxDurationBytes &&
		reason != "" && len(reason) <= maxReasonBytes
}

// destinationChoice holds a safe display name and selection state.
type destinationChoice struct {
	// Name identifies the configured destination.
	Name string
	// Provider names the destination implementation.
	Provider string
	// Selected marks a server default or active release target.
	Selected bool
}

// choices filters the catalog by capability and marks the selected names.
func choices(catalog model.DestinationCatalog, role string, selected []string) []destinationChoice {
	result := make([]destinationChoice, 0, len(catalog.Items))
	for _, d := range catalog.Items {
		if d.Role == role {
			result = append(result, destinationChoice{
				Name:     d.Name,
				Provider: d.Provider,
				Selected: slices.Contains(selected, d.Name),
			})
		}
	}
	return result
}

// formRouting distinguishes an explicit empty notification list from configured defaults.
func formRouting(r *http.Request, release bool) model.ManualRouting {
	routing := model.ManualRouting{Notify: append([]string{}, r.PostForm["notify"]...)}
	if !release || r.PostForm.Get("scope") == "selected" {
		routing.Destinations = append([]string{}, r.PostForm["destinations"]...)
	}
	return routing
}

// validReleaseSelection requires an explicit scope and targets for a scoped release.
func validReleaseSelection(scope string, destinations []string) bool {
	switch scope {
	case "all":
		return true
	case "selected":
		return len(destinations) > 0
	default:
		return false
	}
}

// loadBanHistory reuses the latest page or loads a page anchored to a stable revision.
func loadBanHistory(ctx context.Context, api API, latest model.Record, id string, page int, through int64) (model.Record, int64, error) {
	if page == 1 && through == 0 {
		return latest, latest.Decision.Revision, nil
	}

	// Capture the revision before another request can observe a newer decision.
	if through == 0 {
		through = latest.Decision.Revision
	}

	history, err := api.GetPageThroughRevision(ctx, id, page, through)
	return history, through, err
}
