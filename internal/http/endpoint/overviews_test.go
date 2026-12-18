package endpoint

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseOverviewQuery(t *testing.T) {
	t.Parallel()

	t.Run("accepts one-based pages and filters", func(t *testing.T) {
		t.Parallel()

		values, page, err := parseOverviewQuery("page=2&state=unbanned&ip=203.0.113.42", "ip", "state")
		require.NoError(t, err)
		assert.Equal(t, 2, page)
		assert.Equal(t, "unbanned", values.Get("state"))
	})

	t.Run("rejects duplicate selectors", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseOverviewQuery("page=1&page=2", "state")

		require.Error(t, err)
	})

	t.Run("rejects unrelated selectors", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseOverviewQuery("admin=true", "state")

		require.Error(t, err)
	})

	t.Run("rejects nonpositive pages", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseOverviewQuery("page=0", "state")

		require.Error(t, err)
	})
}

func TestOverviewLinks(t *testing.T) {
	t.Parallel()

	t.Run("retains filters and application prefix", func(t *testing.T) {
		t.Parallel()

		view := overviewLinks("/ui", "/deliveries", 2, 3, url.Values{"status": {"exhausted"}, "destination": {"edge"}}, 0)

		assert.Equal(t, "/ui/deliveries?destination=edge&page=1&status=exhausted", view.Previous)
		assert.Equal(t, "/ui/deliveries?destination=edge&page=3&status=exhausted", view.Next)
	})

	t.Run("anchors history pagination and resets its refresh link", func(t *testing.T) {
		t.Parallel()

		view := overviewLinks("/ui", "/ban-history", 2, 3, url.Values{"state": {"banned"}}, 77)

		assert.Equal(t, "/ui/ban-history?page=1&state=banned&through-sequence=77", view.Previous)
		assert.Equal(t, "/ui/ban-history?page=3&state=banned&through-sequence=77", view.Next)
		assert.Equal(t, "/ui/ban-history?page=1&state=banned", view.Refresh)
	})

	t.Run("first page has no newer link", func(t *testing.T) {
		t.Parallel()

		view := overviewLinks("", "/ban-history", 1, 0, url.Values{}, 0)

		assert.Empty(t, view.Previous)
		assert.Empty(t, view.Next)
	})
}

func TestParseDeliveryFilter(t *testing.T) {
	t.Parallel()

	t.Run("rejects historical status", func(t *testing.T) {
		t.Parallel()
		_, _, err := parseDeliveryFilter("status=superseded")
		require.ErrorContains(t, err, "invalid delivery status")
	})

	t.Run("rejects control characters inside a name", func(t *testing.T) {
		t.Parallel()
		_, _, err := parseDeliveryFilter("destination=a%09b")
		require.ErrorContains(t, err, "invalid destination")
	})

	t.Run("uses the same destination for requests and links", func(t *testing.T) {
		t.Parallel()
		filter, values, err := parseDeliveryFilter("destination=+edge+&page=2")
		require.NoError(t, err)
		assert.Equal(t, "edge", filter.Destination)
		assert.Equal(t, 2, filter.Page)
		links := overviewLinks("", "/deliveries", filter.Page, 3, values, 0)
		assert.Equal(t, "/deliveries?destination=edge&page=3", links.Next)
	})
}

func TestNormalizeIPFilter(t *testing.T) {
	t.Parallel()
	t.Run("accepts an omitted filter", func(t *testing.T) {
		t.Parallel()
		ip, err := normalizeIPFilter("  ")
		require.NoError(t, err)
		assert.Empty(t, ip)
	})
	t.Run("canonicalizes mapped unicast", func(t *testing.T) {
		t.Parallel()
		ip, err := normalizeIPFilter(" ::ffff:203.0.113.42 ")
		require.NoError(t, err)
		assert.Equal(t, "203.0.113.42", ip)
	})
	t.Run("rejects mapped multicast", func(t *testing.T) {
		t.Parallel()
		_, err := normalizeIPFilter("::ffff:224.0.0.1")
		require.Error(t, err)
	})
	t.Run("rejects mapped unspecified", func(t *testing.T) {
		t.Parallel()
		_, err := normalizeIPFilter("::ffff:0.0.0.0")
		require.Error(t, err)
	})
	t.Run("rejects scoped addresses", func(t *testing.T) {
		t.Parallel()
		_, err := normalizeIPFilter("fe80::1%eth0")
		require.Error(t, err)
	})
	t.Run("rejects malformed addresses", func(t *testing.T) {
		t.Parallel()
		_, err := normalizeIPFilter("not-an-ip")
		require.Error(t, err)
	})
}
