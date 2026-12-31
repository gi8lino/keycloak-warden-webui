package endpoint

import (
	"net/http"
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
func CreateBan(api banWriter, pages *Pages) http.HandlerFunc {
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

		finishBanAction(pages, w, r, "/?notice=ban-created")
	}
}

// ReleaseBan releases all or selected active sources of an existing Warden decision.
func ReleaseBan(api banWriter, pages *Pages) http.HandlerFunc {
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

		finishBanAction(pages, w, r, "/?notice=released")
	}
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
