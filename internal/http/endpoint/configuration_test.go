package endpoint

import (
	"context"
	"net/http"
	"testing"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/keycloak-warden/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unavailableConfiguration simulates upstream errors on the new route.
type unavailableConfiguration struct {
	API
	// status is the response code for the configuration request.
	status int
}

// Configuration reports the configured HTTP failure.
func (a unavailableConfiguration) Configuration(context.Context) (model.Configuration, error) {
	return model.Configuration{}, &client.Error{Code: a.status}
}

func TestConfigurationErrors(t *testing.T) {
	t.Parallel()

	for _, code := range []int{http.StatusNotFound, http.StatusForbidden} {
		_, err := readConfiguration(t.Context(), unavailableConfiguration{status: code})
		require.Error(t, err)
		assert.Equal(t, code, upstreamErrorStatus(err))
	}
}
