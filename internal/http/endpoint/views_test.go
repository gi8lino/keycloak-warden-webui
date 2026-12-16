package endpoint

import (
	"bytes"
	"io"
	"log/slog"
	"testing"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/gi8lino/warden-webui/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPageViewRendering(t *testing.T) {
	t.Parallel()
	t.Run("dashboard", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "dashboard", dashboardView{}, "0 on this page")
	})

	t.Run("detail", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "detail", banDetailView{}, "Decision ID:")
	})

	t.Run("ban-history", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "ban-history", banHistoryView{}, "No recorded revisions match these filters.")
	})

	t.Run("deliveries", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "deliveries", deliveriesView{}, "No current enforcement delivery entries match these filters.")
	})

	t.Run("timeline", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "timeline", timelineView{}, "No recorded activity on this page.")
	})

	t.Run("incidents", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "incidents", incidentsView{}, "No incidents recorded on this page.")
	})

	t.Run("notifications", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "notifications", notificationsView{}, "No notification deliveries recorded on this page.")
	})

	t.Run("notification-attempts", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "notification-attempts", notificationAttemptsView{}, "No completed sends recorded on this page.")
	})

	t.Run("maintenance", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "maintenance", maintenanceView{WorkersUnavailable: "workers unavailable"}, "workers unavailable")
	})

	t.Run("users", func(t *testing.T) {
		t.Parallel()

		assertPageViewRenders(t, "users", usersView{}, "No administrator accounts.")
	})

}

// assertPageViewRenders verifies that each typed payload satisfies its HTML template contract.
func assertPageViewRenders(t *testing.T, page string, content any, marker string) {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pages, err := NewPages(web.Assets, "/ui", appkitauth.ModeLocal, logger, nil, "", "test")
	require.NoError(t, err)

	var output bytes.Buffer
	err = pages.templates.ExecuteTemplate(&output, "base.html", pageData{
		Title:   "Test page",
		Page:    page,
		User:    "operator",
		Mode:    appkitauth.ModeLocal,
		Prefix:  "/ui",
		Content: content,
	})
	require.NoError(t, err)
	assert.Contains(t, output.String(), marker)
}
