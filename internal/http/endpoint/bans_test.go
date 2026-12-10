package endpoint

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/gi8lino/keycloak-warden/pkg/model"
	"github.com/gi8lino/warden-webui/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// activePageAPI captures cursor forwarding without implementing unrelated operations.
type activePageAPI struct {
	// API supplies unused operations to the endpoint test.
	API
	// after captures the requested exclusive cursor.
	after string
}

// ListActivePage supplies one page and records its starting position.
func (a *activePageAPI) ListActivePage(_ context.Context, after string) (model.ActiveBanPage, error) {
	a.after = after
	return model.ActiveBanPage{
		Items:       []model.Record{},
		NextAfterIP: "203.0.113.20",
	}, nil
}

// Destinations supplies an empty catalog for the manual-ban form.
func (*activePageAPI) Destinations(context.Context) (model.DestinationCatalog, error) {
	return model.DestinationCatalog{}, nil
}

func TestActiveBanQuery(t *testing.T) {
	t.Parallel()

	t.Run("allows omitted cursor and preserves notice", func(t *testing.T) {
		t.Parallel()

		values, after, err := parseActiveBanQuery("notice=ban-created")
		require.NoError(t, err)
		assert.Empty(t, after)
		assert.Equal(t, "ban-created", values.Get("notice"))
	})

	t.Run("accepts a canonical IPv6 cursor", func(t *testing.T) {
		t.Parallel()

		_, after, err := parseActiveBanQuery("after-ip=2001%3Adb8%3A%3A1")
		require.NoError(t, err)
		assert.Equal(t, "2001:db8::1", after)
	})

	t.Run("rejects unsupported selectors", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseActiveBanQuery("page=2")
		require.Error(t, err)
	})

	t.Run("rejects duplicate cursors", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseActiveBanQuery("after-ip=203.0.113.1&after-ip=203.0.113.2")
		require.Error(t, err)
	})

	t.Run("rejects noncanonical cursors", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseActiveBanQuery("after-ip=::ffff:203.0.113.1")
		require.Error(t, err)
	})

	t.Run("rejects empty cursors", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseActiveBanQuery("after-ip=")
		require.Error(t, err)
	})

	t.Run("forwards a cursor and renders prefix aware navigation", func(t *testing.T) {
		t.Parallel()

		api := &activePageAPI{}
		pages, err := NewPages(web.Assets, "/ui", appkitauth.ModeLocal, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "", "test")
		require.NoError(t, err)
		response := httptest.NewRecorder()
		Dashboard(api, pages)(response, httptest.NewRequest(http.MethodGet, "/ui/?after-ip=203.0.113.10&notice=ban-created", nil))
		require.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "203.0.113.10", api.after)
		assert.Contains(t, response.Body.String(), `href="/ui/?after-ip=203.0.113.20"`)
		assert.Contains(t, response.Body.String(), `href="/ui/"`)
		assert.Contains(t, response.Body.String(), "Next page")
		assert.Contains(t, response.Body.String(), "0 on this page")
	})
}
