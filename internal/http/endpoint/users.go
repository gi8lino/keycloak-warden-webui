package endpoint

import (
	"errors"
	"net/http"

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

		pages.render(r, w, http.StatusOK, pageData{
			Title:               "User administration",
			Page:                "users",
			User:                actor.Name,
			Users:               users,
			Links:               links,
			Pending:             pending,
			LocalLoginEnabled:   identity.LocalLoginEnabled(),
			RegistrationEnabled: identity.RegistrationEnabled(),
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
