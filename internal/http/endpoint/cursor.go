package endpoint

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// cursorNavigation includes a refresh link even on a single page.
type cursorNavigation struct {
	// First, previous and next links for this cursor traversal.
	pagination
	// Refresh starts a fresh traversal with the selected filters.
	Refresh string
}

// Limit previous cursors in the URL even for long traversals.
const maxBackCursors = 48

// parseCursorParams validates the bounded return path for forward-only Warden APIs.
func parseCursorParams(raw, key string, allowed ...string) (url.Values, error) {
	values, err := parseQueryParams(raw, append([]string{key, "trail"}, allowed...)...)
	if err != nil || !values.Has("trail") {
		return values, err
	}
	// One page number precedes at most maxBackCursors return cursors.
	parts := strings.SplitN(values.Get("trail"), ",", maxBackCursors+2)
	if !values.Has(key) || len(parts) > maxBackCursors+1 {
		return nil, errors.New("invalid cursor trail")
	}

	start, err := strconv.ParseInt(parts[0], 10, 32)
	if err != nil || start < 2 {
		return nil, errors.New("invalid cursor trail")
	}
	for _, v := range parts[1:] {
		switch key {
		case "before-id":
			if !model.ValidID(v) {
				return nil, errors.New("invalid ID cursor")
			}
		case "before-number":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 1 {
				return nil, errors.New("invalid attempt cursor")
			}
		}
	}
	return values, nil
}

// parseCursorQuery validates single-valued filters and a positive exclusive cursor.
func parseCursorQuery(raw, key string, allowed ...string) (values url.Values, before int64, err error) {
	values, err = parseCursorParams(raw, key, allowed...)
	if err != nil {
		return nil, 0, err
	}

	if entries, exists := values[key]; exists {
		before, err = strconv.ParseInt(entries[0], 10, 64)
		if err != nil || before < 1 {
			return nil, 0, errors.New("invalid cursor")
		}
	}

	return values, before, nil
}

// cursorLinks preserves filters while replacing the exclusive cursor.
func cursorLinks(prefix, path, key string, next string, filters url.Values) cursorNavigation {
	values := url.Values{}
	for name, entries := range filters {
		if name != key && name != "notice" && name != "trail" {
			values[name] = entries
		}
	}

	link := func() string {
		if encoded := values.Encode(); encoded != "" {
			return prefix + path + "?" + encoded
		}

		return prefix + path
	}
	view := cursorNavigation{Refresh: link(),
		Page: 1}
	current := filters.Get(key)
	if current != "" {
		view.First = view.Refresh
		start := 2
		var back []string
		if trail := filters.Get("trail"); trail != "" {
			parts := strings.Split(trail, ",")
			start, _ = strconv.Atoi(parts[0])
			back = parts[1:]
		}
		view.Page = start + len(back)
		if len(back) > 0 {
			last := len(back) - 1
			values.Set(key, back[last])
			if last > 0 || start > 2 {
				values.Set("trail", strings.Join(append([]string{strconv.Itoa(start)}, back[:last]...), ","))
			}
			view.Previous = link()
		} else if start == 2 {
			view.Previous = view.First
		}
		back = append(back, current)
		if len(back) > maxBackCursors {
			back = back[1:]
			start++
		}
		values.Set("trail", strings.Join(append([]string{strconv.Itoa(start)}, back...), ","))
	}
	if next != "" {
		values.Set(key, next)
		view.Next = link()
	}
	return view
}

// parseIDCursorQuery validates the UUIDv7 cursor and single-valued filters.
func parseIDCursorQuery(raw string, allowed ...string) (url.Values, string, error) {
	values, err := parseCursorParams(raw, "before-id", allowed...)
	if err != nil {
		return nil, "", err
	}

	entries, exists := values["before-id"]
	if !exists {
		return values, "", nil
	}

	before := entries[0]
	if !model.ValidID(before) {
		return nil, "", errors.New("invalid cursor")
	}

	return values, before, nil
}

// attemptCursor formats a positive attempt number or omits an absent cursor.
func attemptCursor(next int64) string {
	if next <= 0 {
		return ""
	}
	return strconv.FormatInt(next, 10)
}
