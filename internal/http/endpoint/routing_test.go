package endpoint

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

func TestDestinationChoices(t *testing.T) {
	t.Parallel()

	catalog := model.DestinationCatalog{
		Items: []model.Destination{
			{
				Name:     "edge",
				Provider: "cloudflare",
				Role:     "enforcement",
			},
			{
				Name:     "future-blocker",
				Provider: "future-provider",
				Role:     "enforcement",
			},
			{
				Name:     "ops",
				Provider: "future-notifier",
				Role:     "notification",
			},
		},
	}

	t.Run("selects enforcement by role regardless of provider", func(t *testing.T) {
		t.Parallel()

		result := choices(catalog, "enforcement", []string{"future-blocker"})

		assert.Equal(t, []destinationChoice{
			{
				Name:     "edge",
				Provider: "cloudflare",
			},
			{
				Name:     "future-blocker",
				Provider: "future-provider",
				Selected: true,
			},
		}, result)
	})

	t.Run("selects notifications by role regardless of provider", func(t *testing.T) {
		t.Parallel()

		result := choices(catalog, "notification", []string{"ops"})

		assert.Equal(t, []destinationChoice{
			{
				Name:     "ops",
				Provider: "future-notifier",
				Selected: true,
			},
		}, result)
	})
}

func TestFormRouting(t *testing.T) {
	t.Parallel()

	t.Run("manual ban forwards explicit selections", func(t *testing.T) {
		t.Parallel()

		request := routingForm(t, url.Values{
			"destinations": {"edge", "firewall"},
			"notify":       {"ops"},
		})

		assert.Equal(t, model.ManualRouting{
			Destinations: []string{"edge", "firewall"},
			Notify:       []string{"ops"},
		}, formRouting(request, false))
	})

	t.Run("empty notification selection suppresses notifications", func(t *testing.T) {
		t.Parallel()

		request := routingForm(t, url.Values{"destinations": {"edge"}})

		assert.Equal(t, model.ManualRouting{
			Destinations: []string{"edge"},
			Notify:       []string{},
		}, formRouting(request, false))
	})

	t.Run("scoped release forwards only selected destinations", func(t *testing.T) {
		t.Parallel()

		request := routingForm(t, url.Values{
			"scope":        {"selected"},
			"destinations": {"firewall"},
		})

		assert.Equal(t, model.ManualRouting{
			Destinations: []string{"firewall"},
			Notify:       []string{},
		}, formRouting(request, true))
	})

	t.Run("release all ignores selected checkboxes", func(t *testing.T) {
		t.Parallel()

		request := routingForm(t, url.Values{
			"scope":        {"all"},
			"destinations": {"edge"},
			"notify":       {"ops"},
		})

		assert.Equal(t, model.ManualRouting{Notify: []string{"ops"}}, formRouting(request, true))
	})
}

// routingForm creates a parsed browser form for manual routing tests.
func routingForm(t *testing.T, values url.Values) *http.Request {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, "/bans", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	require.NoError(t, request.ParseForm())

	return request
}
