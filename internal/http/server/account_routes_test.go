package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountBrowserRoutes(t *testing.T) {
	t.Parallel()

	t.Run("login redirects to setup before initialization", func(t *testing.T) {
		t.Parallel()

		app := localHandlers(t, "")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/login", nil))

		assert.Equal(t, http.StatusSeeOther, response.Code)
		assert.Equal(t, "/setup", response.Header().Get("Location"))
		assert.Empty(t, response.Result().Cookies())
	})

	t.Run("local login renders password change confirmation", func(t *testing.T) {
		t.Parallel()

		app, _ := setupAccountForms(t)
		response := httptest.NewRecorder()
		app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/login?changed=1", nil))

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Body.String(), "Administrator sign in")
		assert.Contains(t, response.Body.String(), "Password changed. Sign in again.")
		assert.Empty(t, response.Result().Cookies())
	})

	t.Run("login rejects credentials submitted in query parameters", func(t *testing.T) {
		t.Parallel()

		app, _ := setupAccountForms(t)
		response := postAccountForm(t, app, "/login?username=owner", url.Values{
			"username": {"owner"},
			"password": {"correct-password"},
		}, nil)

		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), "Invalid login form.")
		assert.Empty(t, response.Result().Cookies())
	})

	t.Run("logout revokes only the active browser session", func(t *testing.T) {
		t.Parallel()

		app, cookie := setupAccountForms(t)
		login := postAccountForm(t, app, "/login", url.Values{
			"username": {"owner"},
			"password": {"correct-password"},
		}, nil)
		require.Equal(t, http.StatusSeeOther, login.Code)
		cookies := login.Result().Cookies()
		require.Len(t, cookies, 1)
		other := cookies[0]
		require.NotEqual(t, cookie.Value, other.Value)

		response := postAccountForm(t, app, "/logout", nil, cookie)
		require.Equal(t, http.StatusSeeOther, response.Code)
		assert.Equal(t, "/login", response.Header().Get("Location"))
		cleared := response.Result().Cookies()
		require.Len(t, cleared, 1)
		assert.Equal(t, cookie.Name, cleared[0].Name)
		assert.Empty(t, cleared[0].Value)
		assert.Less(t, cleared[0].MaxAge, 0)

		request := httptest.NewRequest(http.MethodGet, "/preferences", nil)
		request.AddCookie(cookie)
		rejected := httptest.NewRecorder()
		app.ServeHTTP(rejected, request)
		assert.Equal(t, http.StatusSeeOther, rejected.Code)
		assert.Equal(t, "/login", rejected.Header().Get("Location"))

		assertAccountFormSession(t, app, other)
	})

	t.Run("proxy login and logout direct users to their identity provider", func(t *testing.T) {
		t.Parallel()

		app, _, _ := testHandlers(t, "")
		login := httptest.NewRecorder()
		app.ServeHTTP(login, httptest.NewRequest(http.MethodGet, "/login", nil))
		assert.Equal(t, http.StatusForbidden, login.Code)
		assert.Contains(t, login.Body.String(), "Sign in through the trusted identity proxy.")

		request := authenticatedRequest(http.MethodPost, "/logout", "")
		request.Header.Set("Origin", "http://127.0.0.1:8082")
		logout := httptest.NewRecorder()
		app.ServeHTTP(logout, request)
		assert.Equal(t, http.StatusBadRequest, logout.Code)
		assert.Contains(t, logout.Body.String(), "Sign out through your identity provider.")
		assert.Empty(t, logout.Result().Cookies())
	})

	t.Run("OIDC continuation renders without provider discovery", func(t *testing.T) {
		t.Parallel()

		app := freshExternalHandlers(t, appkitauth.ModeOIDC, "", true)
		setup := postAccountForm(t, app, "/setup", url.Values{
			"setupToken":      {bootstrapSecret},
			"username":        {"owner"},
			"password":        {"correct-password"},
			"confirmPassword": {"correct-password"},
		}, nil)
		require.Equal(t, http.StatusSeeOther, setup.Code)
		require.Equal(t, "/login?continue=1", setup.Header().Get("Location"))

		response := httptest.NewRecorder()
		app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/login?continue=1", nil))
		assert.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Body.String(), "Continue to Warden")
		assert.Empty(t, response.Result().Cookies())
	})

	t.Run("invalid setup confirmation leaves setup available", func(t *testing.T) {
		t.Parallel()

		app := localHandlers(t, "")
		response := postAccountForm(t, app, "/setup", url.Values{
			"setupToken":      {bootstrapSecret},
			"username":        {"owner"},
			"password":        {"correct-password"},
			"confirmPassword": {"different-password"},
		}, nil)
		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), "Passwords do not match.")
		assert.Empty(t, response.Result().Cookies())

		page := httptest.NewRecorder()
		app.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/setup", nil))
		assert.Equal(t, http.StatusOK, page.Code)
	})
}

func TestAdministratorDirectoryRoutes(t *testing.T) {
	t.Parallel()

	t.Run("renders administrator directory without credentials", func(t *testing.T) {
		t.Parallel()

		app, cookie := setupAccountForms(t)
		created := postAccountForm(t, app, "/admin/users", url.Values{
			"operation": {"create"},
			"username":  {"second-operator"},
			"password":  {"second-operator-password"},
		}, cookie)
		require.Equal(t, http.StatusSeeOther, created.Code)

		request := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)

		require.Equal(t, http.StatusOK, response.Code)
		body := response.Body.String()
		assert.Contains(t, body, "owner")
		assert.Contains(t, body, "second-operator")
		assert.Contains(t, body, "Initial administrator")
		assert.Contains(t, body, "Current account")
		assert.Contains(t, body, `href="#add-administrator"`)
		assert.Contains(t, body, `aria-label="Disable second-operator"`)
		assert.NotContains(t, body, `aria-label="Disable owner"`)
		assert.NotContains(t, body, "second-operator-password")
		assert.NotContains(t, body, "correct-password")
	})

	t.Run("rejects unknown account operations", func(t *testing.T) {
		t.Parallel()

		app, cookie := setupAccountForms(t)
		response := postAccountForm(t, app, "/admin/users", url.Values{
			"operation": {"unknown"},
			"username":  {"owner"},
		}, cookie)

		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), "Check the submitted account details")
		assertAccountFormSession(t, app, cookie)
	})
}
