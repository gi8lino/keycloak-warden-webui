package endpoint

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

func TestDeliveryOverview(t *testing.T) {
	t.Parallel()

	status := model.SystemStatus{Destinations: make([]model.DestinationHealth, listPageSize+1)}
	status.Destinations[0] = model.DestinationHealth{Destination: "receiver", Delivered: 34, ExhaustedUnbans: 1}
	status.Destinations[listPageSize] = model.DestinationHealth{Destination: "secondary", Delivered: 22}

	first := deliveryOverview(status, nil, "/ui")
	assert.Equal(t, "/ui/deliveries/overview?page=2", first.Overview.Next)
	second := deliveryOverview(status, url.Values{"page": {"2"}}, "/ui")
	require.Len(t, second.DeliveryHealth, 1)
	assert.Equal(t, "secondary", second.DeliveryHealth[0].Destination)
	assert.Equal(t, "/ui/deliveries/overview", second.Overview.Previous)
	assert.Equal(t, int64(56), second.Delivered)
	assert.Equal(t, int64(1), second.ExhaustedUnbans)
	assertPageViewRenders(t, "delivery-overview", second, "1 failed release")
}
