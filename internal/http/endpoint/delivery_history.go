package endpoint

import (
	"cmp"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

const (
	// historyPageParam names the delivery-history page selector.
	historyPageParam = "history-page"
	// historyThroughRevisionParam pins history to a stable decision revision.
	historyThroughRevisionParam = "history-through-revision"
)

// deliveryHistoryView separates current delivery progress from paginated history.
type deliveryHistoryView struct {
	// Page identifies the currently displayed history page.
	Page int
	// Previous links to the preceding page within the same revision boundary.
	Previous string
	// Next links to the next older page within the same revision boundary.
	Next string
	// Latest refreshes history without retaining an old revision boundary.
	Latest string
	// Current combines known destinations and their latest delivery progress.
	Current []deliveryDestinationView
	// Entries are the selected historical groups, independent of the current decision.
	Entries []model.Delivery
}

// parseHistoryQuery validates the supported pagination selectors before contacting Warden.
func parseHistoryQuery(raw string) (page int, through int64, err error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return 0, 0, err
	}

	page = 1
	for key, entries := range values {
		if len(entries) != 1 {
			return 0, 0, errors.New("duplicate history selector")
		}

		switch key {
		case historyPageParam:
			page, err = strconv.Atoi(entries[0])
			if err != nil || page < 1 {
				return 0, 0, errors.New("invalid history page")
			}
		case historyThroughRevisionParam:
			through, err = strconv.ParseInt(entries[0], 10, 64)
			if err != nil || through < 1 {
				return 0, 0, errors.New("invalid history revision")
			}
		default:
			return 0, 0, errors.New("unsupported history selector")
		}
	}

	return page, through, nil
}

// historyView builds prefix-aware links while keeping the traversal's revision boundary stable.
func historyView(
	prefix, id string,
	page int,
	through int64,
	next int,
	current []deliveryDestinationView,
	entries []model.Delivery,
) deliveryHistoryView {
	path := prefix + "/bans/" + url.PathEscape(id)
	view := deliveryHistoryView{
		Page:    page,
		Latest:  path + "#delivery-history",
		Current: current,
		Entries: entries,
	}

	if page > 1 {
		view.Previous = historyPageURL(path, page-1, through)
	}

	if next > 0 {
		view.Next = historyPageURL(path, next, through)
	}

	return view
}

// historyPageURL encodes selectors without interpolating unchecked query strings into links.
func historyPageURL(path string, page int, through int64) string {
	query := url.Values{historyPageParam: {strconv.Itoa(page)}}
	if through > 0 {
		query.Set(historyThroughRevisionParam, strconv.FormatInt(through, 10))
	}

	return path + "?" + query.Encode() + "#delivery-history"
}

// deliveryStatusView keeps typed delivery progress separate from missing history.
type deliveryStatusView struct {
	// Status is Warden's delivery lifecycle value when known.
	Status model.DeliveryStatus
	// Known distinguishes available progress from an unacknowledged revision with no history.
	Known bool
}

// deliveryDestinationView combines acknowledgement and current status even when
// a destination has never acknowledged a revision.
type deliveryDestinationView struct {
	// Destination identifies Warden's configured target.
	Destination string
	// DesiredRevision is the current revision of this destination.
	DesiredRevision int64
	// State is the destination-specific desired state.
	State model.DecisionState
	// ExpiresAt is the destination-specific expiry.
	ExpiresAt time.Time
	// AcknowledgedRevision is the last confirmed revision, if any.
	AcknowledgedRevision int64
	// HasAcknowledgement distinguishes a missing acknowledgement from revision zero.
	HasAcknowledgement bool
	// Progress reports current delivery state only when supported by Warden's data.
	Progress deliveryStatusView
}

// deliveryStatus reports known current progress without guessing from older attempts.
func deliveryStatus(ack model.Acknowledgement, revision int64, history []model.Delivery) deliveryStatusView {
	if ack.Revision > 0 && ack.Revision >= revision {
		return deliveryStatusView{
			Status: model.DeliveryDelivered,
			Known:  true,
		}
	}

	for _, delivery := range history {
		if delivery.Destination == ack.Destination && delivery.Revision == revision {
			return deliveryStatusView{
				Status: delivery.Status,
				Known:  delivery.Status.Valid(),
			}
		}
	}

	return deliveryStatusView{}
}

// currentDeliveryViews merges acknowledgements with the complete current-revision
// status snapshot, independently of paginated delivery attempts.
// Older history is never interpreted as evidence of current delivery progress.
func currentDeliveryViews(record model.Record) []deliveryDestinationView {
	views := make(map[string]deliveryDestinationView, len(record.Deliveries))
	for _, ack := range record.Deliveries {
		views[ack.Destination] = deliveryDestinationView{
			Destination:          ack.Destination,
			DesiredRevision:      ack.DesiredRevision,
			State:                ack.State,
			ExpiresAt:            ack.ExpiresAt,
			AcknowledgedRevision: ack.Revision,
			HasAcknowledgement:   ack.Revision > 0,
			Progress:             deliveryStatus(ack, ack.DesiredRevision, record.CurrentDeliveries),
		}
	}
	for _, entry := range record.CurrentDeliveries {
		view, exists := views[entry.Destination]
		if exists && view.DesiredRevision != entry.Revision {
			continue
		}
		view.Destination = entry.Destination
		view.DesiredRevision = entry.Revision
		view.State = entry.DesiredState
		view.ExpiresAt = entry.ExpiresAt
		view.Progress = deliveryStatusView{Status: entry.Status, Known: entry.Status.Valid()}
		if entry.Status == model.DeliveryDelivered {
			view.AcknowledgedRevision = entry.Revision
			view.HasAcknowledgement = true
		}
		views[entry.Destination] = view
	}

	if len(views) == 0 {
		return []deliveryDestinationView{}
	}

	return slices.SortedFunc(maps.Values(views), func(a, b deliveryDestinationView) int {
		return cmp.Compare(a.Destination, b.Destination)
	})
}

// newestAttempts returns a reversed copy so recent outcomes appear first without mutating API data.
func newestAttempts(attempts []model.DeliveryAttempt) []model.DeliveryAttempt {
	result := slices.Clone(attempts)
	slices.Reverse(result)

	return result
}
