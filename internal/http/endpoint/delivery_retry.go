package endpoint

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// maxDestinationBytes matches the Warden destination filter limit.
const maxDestinationBytes = 128

// RetryDelivery validates a browser form and sends the verified account identity to Warden.
func RetryDelivery(api deliveryWriter, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := parseForm(w, r); err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid retry form.")
			return
		}

		request, err := parseRetryRequest(r)
		if err != nil {
			pages.Problem(r, w, http.StatusBadRequest, "Invalid delivery retry.")
			return
		}

		err = pages.auditAction(
			r,
			actionRetry,
			func() error {
				return api.RetryDelivery(r.Context(), request)
			},
			"decision_id", request.DecisionID,
			"revision", request.Revision,
			"destination", request.Destination,
		)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		finishBanAction(pages, w, r, "/deliveries?notice=retry-queued")
	}
}

// parseRetryRequest parses and validates a delivery retry form.
func parseRetryRequest(r *http.Request) (model.RetryRequest, error) {
	id := r.PathValue("id")
	if !validID(id) {
		return model.RetryRequest{}, errors.New("invalid decision ID")
	}

	if len(r.PostForm["revision"]) != 1 || len(r.PostForm["destination"]) != 1 {
		return model.RetryRequest{}, errors.New("expected exactly one revision and destination")
	}

	revision, err := strconv.ParseInt(r.PostForm.Get("revision"), 10, 64)
	if err != nil || revision < 1 {
		return model.RetryRequest{}, errors.New("invalid revision")
	}

	destination := r.PostForm.Get("destination")
	if !validDestination(destination) {
		return model.RetryRequest{}, errors.New("invalid destination")
	}

	return model.RetryRequest{
		DecisionID:  id,
		Revision:    revision,
		Destination: destination,
		Actor:       currentUser(r).Name,
	}, nil
}

// validDestination reports whether a delivery destination is valid.
func validDestination(destination string) bool {
	return destination != "" &&
		len(destination) <= maxDestinationBytes &&
		strings.TrimSpace(destination) == destination &&
		!strings.ContainsAny(destination, "\x00\r\n\t")
}
