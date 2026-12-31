package endpoint

import (
	"errors"
	"maps"
	"net/url"
	"strconv"
)

const (
	// overviewPageParam names the one-based overview page selector.
	overviewPageParam = "page"
	// overviewIPParam names the address filter.
	overviewIPParam = "ip"
	// overviewStateParam names the desired decision state filter.
	overviewStateParam = "state"
	// overviewStatusParam names the delivery status filter.
	overviewStatusParam = "status"
	// overviewDestinationParam names the destination filter.
	overviewDestinationParam = "destination"
	// overviewThroughParam pins history to a stable sequence.
	overviewThroughParam = "through-sequence"
)

// pagination holds server-generated links for a single list.
type pagination struct {
	// Page is the one-based position in this traversal.
	Page int
	// First returns to the beginning of the same snapshot.
	First string
	// Previous returns to the preceding page.
	Previous string
	// Next advances one page.
	Next string
}

// pageLinks keeps first, previous and next navigation consistent across numbered lists.
func pageLinks(page, next int, link func(int) string) pagination {
	nav := pagination{Page: page}
	if page > 1 {
		nav.First = link(1)
		nav.Previous = link(page - 1)
	}

	if next > 0 {
		nav.Next = link(next)
	}

	return nav
}

// overviewNavigation supplies bounded, prefix-aware pagination and active filters.
type overviewNavigation struct {
	// Numbered page links with the current filters.
	pagination
	// Refresh reloads the first page using the same filters.
	Refresh string
	// IP is the current exact-IP filter.
	IP string
	// State is the current desired-state filter.
	State string
	// Status is the current delivery-status filter.
	Status string
	// Destination is the current provider filter.
	Destination string
}

// parseOverviewQuery accepts only single-valued supported filters.
func parseOverviewQuery(raw string, allowed ...string) (url.Values, int, error) {
	values, err := parseQueryParams(raw, append([]string{overviewPageParam}, allowed...)...)
	if err != nil {
		return nil, 0, err
	}

	page := 1
	if entries, exists := values[overviewPageParam]; exists {
		page, err = strconv.Atoi(entries[0])
		if err != nil || page < 1 {
			return nil, 0, errors.New("invalid page")
		}
	}

	return values, page, nil
}

// overviewLinks preserves the selected filters across numbered pages.
func overviewLinks(prefix, path string, page, next int, filters url.Values, through int64) overviewNavigation {
	view := overviewNavigation{
		IP:          filters.Get(overviewIPParam),
		State:       filters.Get(overviewStateParam),
		Status:      filters.Get(overviewStatusParam),
		Destination: filters.Get(overviewDestinationParam),
	}

	link := func(page int, sequence int64) string {
		query := url.Values{}
		maps.Copy(query, filters)
		query.Del("notice")
		query.Del(overviewThroughParam)
		query.Set(overviewPageParam, strconv.Itoa(page))

		if sequence > 0 && path == "/ban-history" {
			query.Set(overviewThroughParam, strconv.FormatInt(sequence, 10))
		}

		return prefix + path + "?" + query.Encode()
	}

	// Refresh starts a new snapshot. Page navigation keeps the current one.
	view.Refresh = link(1, 0)

	view.pagination = pageLinks(page, next, func(n int) string { return link(n, through) })

	return view
}

// listPageSize matches the history and enforcement lists.
const listPageSize = 20

// listPage selects one server-rendered page while preserving other page selectors.
func listPage[T any](items []T, query url.Values, key, path string) ([]T, pagination) {
	page, _ := strconv.Atoi(query.Get(key))
	last := max(1, (len(items)+listPageSize-1)/listPageSize)
	page = min(max(page, 1), last)

	link := func(n int) string {
		values := maps.Clone(query)
		if values == nil {
			values = url.Values{}
		}
		values.Del(key)
		if n > 1 {
			values.Set(key, strconv.Itoa(n))
		}

		if len(values) == 0 {
			return path
		}

		return path + "?" + values.Encode()
	}

	next := 0
	if page < last {
		next = page + 1
	}

	start := (page - 1) * listPageSize
	end := min(start+listPageSize, len(items))
	return items[start:end], pageLinks(page, next, link)
}
