package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminRoutesRequireAuthentication(t *testing.T) {
	t.Parallel()

	app, _, api := testHandlers(t, "/ui")
	const id = "018f1234-5678-7000-8000-000000000001"

	// Exercise every protected method, including writes with a valid origin.
	for _, route := range []string{
		"GET /admin/users",
		"POST /admin/users",
		"POST /preferences/profile",
		"POST /preferences/theme",
		"GET /preferences",
		"GET /account/password",
		"POST /account/password",
		"POST /logout",
		"GET /",
		"GET /activity",
		"GET /system",
		"GET /system/maintenance",
		"GET /deliveries/overview",
		"GET /configuration",
		"GET /ban-history",
		"GET /deliveries",
		"GET /bans/" + id,
		"POST /bans",
		"POST /bans/" + id + "/release",
		"POST /bans/" + id + "/retry",
		"GET /incidents",
		"GET /notifications",
		"GET /notifications/" + id + "/attempts",
		"POST /notifications/" + id + "/retry",
		"POST /system/prune",
	} {
		t.Run(route, func(t *testing.T) {
			method, path, _ := strings.Cut(route, " ")

			request := authenticatedRequest(method, "/ui"+path, "")
			request.Header.Set("Origin", "http://127.0.0.1:8082")
			request.RemoteAddr = "198.51.100.2:23232"
			response := httptest.NewRecorder()
			app.ServeHTTP(response, request)

			require.Equal(t, http.StatusSeeOther, response.Code)
			assert.Equal(t, "/ui/login", response.Header().Get("Location"))

			request = authenticatedRequest(method, "/ui"+path, "")
			request.Header.Set("Origin", "http://127.0.0.1:8082")
			request.Header.Set("X-Forwarded-Groups", "unprivileged")
			response = httptest.NewRecorder()
			app.ServeHTTP(response, request)

			assert.Equal(t, http.StatusForbidden, response.Code)
		})
	}

	assert.Zero(t, api.banCalls.Load())
	assert.Zero(t, api.maintenanceCalls.Load())
	assert.Nil(t, api.notificationID.Load())
}

func TestIncidentAndNotificationRoutes(t *testing.T) {
	t.Parallel()

	t.Run("incidents retain filters and prefix", func(t *testing.T) {
		t.Parallel()

		app, _, api := testHandlers(t, "/ui")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/ui/incidents?rule=brute-force&kind=user&before-id=018f1234-5678-7000-8000-000000000090", ""))

		assert.Equal(t, "018f1234-5678-7000-8000-000000000090", api.incidentFilter.BeforeID)
		assert.Equal(t, "brute-force", api.incidentFilter.Rule)
		assert.Equal(t, "user", api.incidentFilter.Kind)
		require.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Body.String(), "LOGIN_ERROR")
		assert.Contains(t, response.Body.String(), "/ui/incidents?before-id=018f1234-5678-7000-8000-000000000042&amp;kind=user&amp;rule=brute-force")
	})

	t.Run("rejects duplicate cursor", func(t *testing.T) {
		t.Parallel()

		app, _, _ := testHandlers(t, "")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/incidents?before-id=1&before-id=2", ""))

		assert.Equal(t, http.StatusBadRequest, response.Code)
	})

	t.Run("rejects invalid kind", func(t *testing.T) {
		t.Parallel()

		app, _, _ := testHandlers(t, "")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/incidents?kind=unknown", ""))

		assert.Equal(t, http.StatusBadRequest, response.Code)
	})

	t.Run("shows exhausted notifications and escapes provider errors", func(t *testing.T) {
		t.Parallel()

		app, _, api := testHandlers(t, "/ui")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/ui/notifications?before-id=018f1234-5678-7000-8000-000000000010", ""))

		assert.Equal(t, "018f1234-5678-7000-8000-000000000010", api.notificationBeforeID)
		require.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Body.String(), "slack-security")
		assert.Contains(t, response.Body.String(), "&lt;script&gt;alert(1)&lt;/script&gt;")
		assert.NotContains(t, response.Body.String(), "<script>alert(1)</script>")
		assert.Contains(t, response.Body.String(), "/ui/notifications/018f1234-5678-7000-8000-000000000007/retry")
		assert.Contains(t, response.Body.String(), "/ui/notifications?before-id=018f1234-5678-7000-8000-000000000007")
	})

	t.Run("shows notification attempts", func(t *testing.T) {
		t.Parallel()

		app, _, api := testHandlers(t, "/ui")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/ui/notifications/018f1234-5678-7000-8000-000000000007/attempts?before-number=4", ""))

		assert.Equal(t, new("018f1234-5678-7000-8000-000000000007"), api.notificationID.Load())
		assert.Equal(t, int64(4), api.attemptBeforeNumber)
		require.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Body.String(), "receiver unavailable")
		assert.Contains(t, response.Body.String(), "/ui/notifications/018f1234-5678-7000-8000-000000000007/attempts?before-number=3")
	})

	t.Run("retry uses authenticated identity", func(t *testing.T) {
		t.Parallel()

		app, _, api := testHandlers(t, "/ui")
		request := authenticatedRequest(http.MethodPost, "/ui/notifications/018f1234-5678-7000-8000-000000000007/retry", "actor=forged")
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Origin", "http://127.0.0.1:8082")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)

		require.Equal(t, http.StatusSeeOther, response.Code)
		assert.Equal(t, "/ui/notifications?notice=retry-queued", response.Header().Get("Location"))
		assert.Equal(t, new("018f1234-5678-7000-8000-000000000007"), api.notificationID.Load())
		assert.Equal(t, "operator", api.notificationActor)
	})

	t.Run("rejects cross-site retry", func(t *testing.T) {
		t.Parallel()

		app, _, api := testHandlers(t, "")
		request := authenticatedRequest(http.MethodPost, "/notifications/018f1234-5678-7000-8000-000000000007/retry", "")
		request.Header.Set("Origin", "https://attacker.example")
		request.Header.Set("Sec-Fetch-Site", "cross-site")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)

		assert.Equal(t, http.StatusForbidden, response.Code)
		assert.Nil(t, api.notificationID.Load())
	})

	t.Run("rejects invalid delivery ID", func(t *testing.T) {
		t.Parallel()

		app, _, api := testHandlers(t, "")
		request := authenticatedRequest(http.MethodPost, "/notifications/0/retry", "")
		request.Header.Set("Origin", "http://127.0.0.1:8082")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)

		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Nil(t, api.notificationID.Load())
	})

	t.Run("requires authentication", func(t *testing.T) {
		t.Parallel()

		app, _, _ := testHandlers(t, "")
		response := httptest.NewRecorder()
		request := authenticatedRequest(http.MethodGet, "/notifications", "")
		request.RemoteAddr = "198.51.100.2:23232"
		app.ServeHTTP(response, request)

		assert.Equal(t, http.StatusSeeOther, response.Code)
	})

	t.Run("removed aliases return not found", func(t *testing.T) {
		t.Parallel()
		app, _, _ := testHandlers(t, "")
		for _, path := range []string{"/observations", "/maintenance", "/deliveries/health", "/bans/018f1234-5678-7000-8000-000000000001/timeline"} {
			response := httptest.NewRecorder()
			app.ServeHTTP(response, authenticatedRequest(http.MethodGet, path, ""))
			assert.Equal(t, http.StatusNotFound, response.Code, path)
		}
	})
}
