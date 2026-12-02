package endpoint

import (
	"fmt"
	"net/url"
	"slices"
)

// parseQueryParams parses a raw URL query and rejects unsupported or repeated parameters.
func parseQueryParams(raw string, allowed ...string) (url.Values, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return nil, err
	}

	for name, entries := range values {
		if !slices.Contains(allowed, name) {
			return nil, fmt.Errorf("unsupported query parameter %q", name)
		}

		if len(entries) != 1 {
			return nil, fmt.Errorf("query parameter %q must occur exactly once", name)
		}
	}

	return values, nil
}
