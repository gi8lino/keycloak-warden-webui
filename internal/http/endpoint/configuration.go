package endpoint

import (
	"context"
	"net/http"
	"slices"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// configurationView separates destinations by role and distinguishes older servers from empty rule sets.
type configurationView struct {
	// Rules contains enabled detection rules in evaluation order.
	Rules []model.DetectionRule

	// ObserveOnly indicates whether Warden suppresses new bans.
	ObserveOnly bool
	// Enforcement lists providers that apply bans.
	Enforcement []destinationRow
	// Notifications lists incident notification providers.
	Notifications []destinationRow
}

// destinationRow shows a destination and its manual routing default.
type destinationRow struct {
	// Destination contains only the public provider metadata.
	model.Destination
	// Default indicates a preselected destination for manual actions.
	Default bool
}

// Configuration displays the effective policy without offering mutations.
func Configuration(api configurationReader, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		view, err := readConfiguration(r.Context(), api)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		pages.render(r, w, http.StatusOK, pageData{
			Title:   "Configuration",
			Page:    "configuration",
			User:    currentUser(r).Name,
			Content: view,
		})
	}
}

// readConfiguration groups the enabled rules and their configured targets.
func readConfiguration(ctx context.Context, api configurationReader) (configurationView, error) {
	cfg, err := api.Configuration(ctx)
	if err != nil {
		return configurationView{}, err
	}

	view := destinationConfiguration(cfg.Destinations)
	view.Rules = cfg.Rules
	return view, nil
}

// destinationConfiguration preserves catalog order within each destination role.
func destinationConfiguration(catalog model.DestinationCatalog) configurationView {
	view := configurationView{ObserveOnly: catalog.ObserveOnly}
	for _, item := range catalog.Items {
		row := destinationRow{Destination: item}
		switch item.Role {
		case "enforcement":
			row.Default = slices.Contains(catalog.Defaults.Destinations, item.Name)
			view.Enforcement = append(view.Enforcement, row)
		case "notification":
			row.Default = slices.Contains(catalog.Defaults.Notify, item.Name)
			view.Notifications = append(view.Notifications, row)
		}
	}

	return view
}
