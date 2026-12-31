package endpoint

import (
	"net/http"
	"strings"
	"unicode"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// maxRuleNameBytes matches the Warden rule name limit.
const maxRuleNameBytes = 64

// Incidents displays recorded threshold hits independently of ban decisions.
func Incidents(api incidentReader, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		values, before, err := parseIDCursorQuery(r.URL.RawQuery, "rule", "kind")
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid incident filters.")
			return
		}

		rule, kind := values.Get("rule"), values.Get("kind")
		if !validIncidentRuleFilter(rule) || !validIncidentKindFilter(kind) {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid incident filters.")
			return
		}

		filter := client.IncidentFilter{
			BeforeID: before,
			Rule:     rule,
			Kind:     kind,
		}

		result, err := api.ListIncidents(r.Context(), filter)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		pages.render(r, w, http.StatusOK, pageData{
			Title: "Incidents",
			Page:  "incidents",
			User:  currentUser(r).Name,
			Content: incidentsView{
				Incidents:      result,
				IncidentFilter: filter,
				Cursor:         cursorLinks(pages.prefix, "/incidents", "before-id", result.NextBeforeID, values),
			},
		})
	}
}

// validIncidentRuleFilter accepts an optional bounded rule name without whitespace or controls.
func validIncidentRuleFilter(rule string) bool {
	if len(rule) > maxRuleNameBytes {
		return false
	}

	return !strings.ContainsFunc(rule, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

// validIncidentKindFilter accepts an optional supported event category.
func validIncidentKindFilter(kind string) bool {
	return kind == "" || model.EventKind(kind).Valid()
}
