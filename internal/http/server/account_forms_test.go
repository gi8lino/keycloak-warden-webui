package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupAccountForms creates a local administrator and returns its authenticated browser cookie.
func setupAccountForms(t *testing.T) (http.Handler, *http.Cookie) {
	t.Helper()
	app := localHandlers(t, "")
	setup := postAccountForm(t, app, "/setup", url.Values{
		"setupToken":      {bootstrapSecret},
		"username":        {"owner"},
		"password":        {"correct-password"},
		"confirmPassword": {"correct-password"},
	}, nil)
	require.Equal(t, http.StatusSeeOther, setup.Code)
	login := postAccountForm(t, app, "/login", url.Values{
		"username": {"owner"},
		"password": {"correct-password"},
	}, nil)
	require.Equal(t, http.StatusSeeOther, login.Code)
	cookies := login.Result().Cookies()
	require.Len(t, cookies, 1)
	return app, cookies[0]
}

func TestAccountFormRejections(t *testing.T) {
	t.Parallel()
	t.Run("invalid login does not issue a session", func(t *testing.T) {
		t.Parallel()
		app, _ := setupAccountForms(t)
		response := postAccountForm(t, app, "/login", url.Values{
			"username": {"owner"},
			"password": {"wrong-password"},
		}, nil)
		assert.Equal(t, http.StatusUnauthorized, response.Code)
		assert.Contains(t, response.Body.String(), "Invalid username or password.")
		assert.Empty(t, response.Result().Cookies())
		assert.NotContains(t, response.Body.String(), "wrong-password")
	})
	t.Run("mismatched passwords keep the existing session", func(t *testing.T) {
		t.Parallel()
		app, cookie := setupAccountForms(t)
		response := postAccountForm(t, app, "/account/password", url.Values{
			"currentPassword": {"correct-password"},
			"newPassword":     {"replacement-password"},
			"confirmPassword": {"different-password"},
		}, cookie)
		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), "New passwords do not match.")
		assertAccountFormSession(t, app, cookie)
	})
	t.Run("wrong current password does not revoke the session", func(t *testing.T) {
		t.Parallel()
		app, cookie := setupAccountForms(t)
		response := postAccountForm(t, app, "/account/password", url.Values{
			"currentPassword": {"wrong-password"},
			"newPassword":     {"replacement-password"},
			"confirmPassword": {"replacement-password"},
		}, cookie)
		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), "Current password is incorrect.")
		assert.NotContains(t, response.Body.String(), "replacement-password")
		assertAccountFormSession(t, app, cookie)
	})
	t.Run("short replacement password does not revoke the session", func(t *testing.T) {
		t.Parallel()
		app, cookie := setupAccountForms(t)
		response := postAccountForm(t, app, "/account/password", url.Values{
			"currentPassword": {"correct-password"},
			"newPassword":     {"short"},
			"confirmPassword": {"short"},
		}, cookie)
		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), "New password must contain 12–72 bytes.")
		assertAccountFormSession(t, app, cookie)
	})
	t.Run("profile update is persisted for the authenticated account", func(t *testing.T) {
		t.Parallel()
		app, cookie := setupAccountForms(t)
		response := postAccountForm(t, app, "/preferences/profile", url.Values{
			"displayName": {"New Operator"},
		}, cookie)
		require.Equal(t, http.StatusSeeOther, response.Code)
		assert.Equal(t, "/preferences", response.Header().Get("Location"))
		page := assertAccountFormSession(t, app, cookie)
		assert.Contains(t, page.Body.String(), `value="New Operator"`)
	})
	t.Run("invalid display name is rejected", func(t *testing.T) {
		t.Parallel()
		app, cookie := setupAccountForms(t)
		response := postAccountForm(t, app, "/preferences/profile", url.Values{
			"displayName": {"Invalid\nName"},
		}, cookie)
		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), "no control characters")
		assertAccountFormSession(t, app, cookie)
	})
	t.Run("unknown theme is rejected", func(t *testing.T) {
		t.Parallel()
		app, cookie := setupAccountForms(t)
		response := postAccountForm(t, app, "/preferences/theme", url.Values{
			"theme": {"nonexistent-theme"},
		}, cookie)
		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), "Unknown theme.")
		assertAccountFormSession(t, app, cookie)
	})
}

// assertAccountFormSession confirms a rejected update did not invalidate the active browser session.
func assertAccountFormSession(t *testing.T, app http.Handler, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/preferences", nil)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	app.ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), "Change password")
	return response
}
