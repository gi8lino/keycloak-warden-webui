package endpoint

import (
	"errors"
	"github.com/gi8lino/keycloak-warden/pkg/model"
	"net/url"
	"slices"
	"strconv"
)

// cursorNavigation contains links to the newest and next older page.
type cursorNavigation struct {
	// Refresh reloads the newest page with the current filters.
	Refresh string
	// Next loads the next older page, when available.
	Next string
}

// parseCursorQuery validates single-valued filters and a positive exclusive cursor.
func parseCursorQuery(raw, key string, allowed ...string) (values url.Values, before int64, err error) {
	values, err = url.ParseQuery(raw)
	if err != nil {
		return nil, 0, err
	}

	for name, entries := range values {
		if len(entries) != 1 {
			return nil, 0, errors.New("duplicate query parameter")
		}

		// Handle the cursor separately from ordinary filters.
		if name == key {
			before, err = strconv.ParseInt(entries[0], 10, 64)
			if err != nil || before < 1 {
				return nil, 0, errors.New("invalid cursor")
			}

			continue
		}

		if !slices.Contains(allowed, name) {
			return nil, 0, errors.New("unsupported query parameter")
		}
	}

	return values, before, nil
}

// cursorLinks preserves filters while replacing the exclusive cursor.
func cursorLinks(prefix, path, key string, next string, filters url.Values) cursorNavigation {
	values := url.Values{}
	for name, entries := range filters {
		if name != key && name != "notice" {
			values[name] = entries
		}
	}

	link := func() string {
		if encoded := values.Encode(); encoded != "" {
			return prefix + path + "?" + encoded
		}

		return prefix + path
	}
	view := cursorNavigation{Refresh: link()}

	if next != "" {
		values.Set(key, next)
		view.Next = link()
	}

	return view
}

// parseIDCursorQuery validates the UUIDv7 cursor and single-valued filters.
func parseIDCursorQuery(raw string, allowed ...string) (url.Values, string, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return nil, "", err
	}
	for key, entries := range values {
		if len(entries) != 1 {
			return nil, "", errors.New("duplicate query parameter")
		}
		if key == "before-id" {
			if !model.ValidID(entries[0]) {
				return nil, "", errors.New("invalid cursor")
			}
			continue
		}
		if !slices.Contains(allowed, key) {
			return nil, "", errors.New("unsupported query parameter")
		}
	}
	return values, values.Get("before-id"), nil
}

// attemptCursor formats a positive attempt number or omits an absent cursor.
func attemptCursor(next int64) string {
	if next <= 0 {
		return ""
	}
	return strconv.FormatInt(next, 10)
}
