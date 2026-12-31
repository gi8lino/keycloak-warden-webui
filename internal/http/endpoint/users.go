package endpoint

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	appkitauth "github.com/containeroo/appkit/auth"
	"github.com/gi8lino/warden-webui/internal/accounts"
	"github.com/gi8lino/warden-webui/internal/http/auth"
)

// Users displays the local administrator directory and verified identity mappings.
func Users(identity *auth.Service, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor := currentUser(r)
		if actor.Name == "" {
			NotFound(pages)(w, r)
			return
		}

		values, err := parseQueryParams(r.URL.RawQuery, "page", "links-page", "pending-page", "q")
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid directory page.")
			return
		}
		for key, v := range values {
			if key == "q" {
				continue
			}
			n, err := strconv.Atoi(v[0])
			if err != nil || n < 1 {
				pages.Problem(r, w, http.StatusBadRequest, "Invalid directory page.")
				return
			}
		}

		users, err := identity.Accounts.LocalUsers(r.Context(), actor)
		if err != nil {
			pages.failure(r, w, err, "Unable to list users.")
			return
		}

		links, err := identity.Accounts.IdentityLinks(r.Context())
		if err != nil {
			pages.failure(r, w, err, "Unable to list mappings.")
			return
		}

		pending, err := identity.Accounts.PendingIdentities(r.Context())
		if err != nil {
			pages.failure(r, w, err, "Unable to list pending identities.")
			return
		}

		path := pages.prefix + "/admin/users"
		search := strings.TrimSpace(values.Get("q"))
		matches := users
		if search != "" {
			matches = slices.DeleteFunc(slices.Clone(users), func(u accounts.LocalUser) bool {
				return !strings.Contains(strings.ToLower(u.Username+" "+u.Profile.Label(u.Username)), strings.ToLower(search))
			})
		}
		visibleUsers, userPages := listPage(matches, values, "page", path)
		links, linkPages := listPage(links, values, "links-page", path)
		pending, pendingPages := listPage(pending, values, "pending-page", path)

		pages.render(r, w, http.StatusOK, pageData{
			Title: "Users",
			Page:  "users",
			User:  actor.Name,
			Content: usersView{Search: search,
				Directory:           users,
				Users:               visibleUsers,
				UserPages:           userPages,
				LinkPages:           linkPages,
				PendingPages:        pendingPages,
				Links:               links,
				Pending:             pending,
				LocalLoginEnabled:   identity.LocalLoginEnabled(),
				RegistrationEnabled: identity.RegistrationEnabled(),
			},
		})
	}
}

// UpdateUser processes an administrator directory mutation independently of page rendering.
func UpdateUser(identity *auth.Service, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor := currentUser(r)
		if actor.Name == "" {
			NotFound(pages)(w, r)
			return
		}

		if err := parseForm(w, r); err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid user form.")
			return
		}

		err := updateUser(identity, r, actor)
		if err == nil {
			pages.redirect(w, r, "/admin/users")
			return
		}

		switch {
		case errors.Is(err, appkitauth.ErrForbidden):
			pages.Problem(r, w, http.StatusForbidden, "This operation is not available.")
		case errors.Is(err, accounts.ErrUsernameTaken):
			pages.Problem(r, w, http.StatusConflict, "Username already exists.")
		case errors.Is(err, accounts.ErrAccountUnavailable):
			pages.Problem(r, w, http.StatusConflict, "This account cannot be changed.")
		case errors.Is(err, accounts.ErrInvalidLocalInput):
			pages.Problem(r, w, http.StatusBadRequest, "Check the submitted account details and any password requirements.")
		default:
			pages.failure(r, w, err, "Unable to update user.")
		}
	}
}

// updateUser applies an explicit account operation from the submitted form.
func updateUser(identity *auth.Service, r *http.Request, actor auth.User) error {
	name := r.PostForm.Get("username")
	switch r.PostForm.Get("operation") {
	case "link", "unlink":
		return identity.Accounts.UpdateIdentity(r.Context(), actor, name, r.PostForm.Get("subject"), r.PostForm.Get("operation") == "link")
	case "approve":
		return identity.Accounts.ApproveExternalAccount(r.Context(), actor, name, r.PostForm.Get("subject"))
	case "create":
		return identity.Accounts.CreateLocalUser(r.Context(), actor, name, r.PostForm.Get("password"))
	case "enable":
		return identity.Accounts.SetLocalAccess(r.Context(), actor, name, true)
	case "disable":
		return identity.Accounts.SetLocalAccess(r.Context(), actor, name, false)
	default:
		return accounts.ErrInvalidLocalInput
	}
}
