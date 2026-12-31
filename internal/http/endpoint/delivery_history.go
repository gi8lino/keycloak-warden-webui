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
	historyPageParam = "delivery-page"
	// historyThroughRevisionParam pins history to a stable decision revision.
	historyThroughRevisionParam = "through"
)

// deliveryHistoryView separates current delivery progress from paginated history.
type deliveryHistoryView struct {
	pagination
	// Latest refreshes history without retaining an old revision boundary.
	Latest string
	// Delivered counts confirmed current destinations.
	Delivered int
	// Current combines known destinations and their latest delivery progress.
	Current []deliveryDestinationView
	// Rows groups the page's deliveries by revision, newest first.
	Rows []deliveryRevision
}

// deliveryRevision keeps each destination's desired state and attempts together.
type deliveryRevision struct {
	// Number identifies the revision within this decision.
	Number int64
	// Deliveries indexes the destinations affected by this revision.
	Deliveries map[string]model.Delivery
}

// deliveryRows groups deliveries in Warden's newest-first revision order.
func deliveryRows(entries []model.Delivery) []deliveryRevision {
	var rows []deliveryRevision
	for _, entry := range entries {
		if len(rows) == 0 || rows[len(rows)-1].Number != entry.Revision {
			rows = append(rows, deliveryRevision{
				Number:     entry.Revision,
				Deliveries: make(map[string]model.Delivery),
			})
		}

		rows[len(rows)-1].Deliveries[entry.Destination] = entry
	}

	return rows
}

// parseHistoryQuery validates the supported pagination selectors before contacting Warden.
func parseHistoryQuery(raw string) (page int, through int64, activity int, err error) {
	values, err := parseQueryParams(raw, historyPageParam, historyThroughRevisionParam, overviewPageParam)
	if err != nil {
		return 0, 0, 0, err
	}

	page = 1
	if entries, exists := values[historyPageParam]; exists {
		page, err = strconv.Atoi(entries[0])
		if err != nil || page < 1 {
			return 0, 0, 0, errors.New("invalid history page")
		}
	}

	if entries, exists := values[historyThroughRevisionParam]; exists {
		through, err = strconv.ParseInt(entries[0], 10, 64)
		if err != nil || through < 1 {
			return 0, 0, 0, errors.New("invalid history revision")
		}
	}

	if values.Has(overviewPageParam) {
		activity, err = strconv.Atoi(values.Get(overviewPageParam))
		if err != nil || activity < 1 {
			return 0, 0, 0, errors.New("invalid activity page")
		}
	}
	return page, through, activity, nil
}

// historyView builds prefix-aware links while keeping the traversal's revision boundary stable.
func historyView(
	prefix, id string,
	page int,
	through int64,
	next, activity int,
	current []deliveryDestinationView,
	entries []model.Delivery,
) deliveryHistoryView {
	path := prefix + "/bans/" + url.PathEscape(id)
	link := func(n int) string {
		return historyPageURL(path, n, through, activity) + "#delivery-history"
	}

	rows := deliveryRows(entries)

	view := deliveryHistoryView{
		pagination: pageLinks(page, next, link),
		Latest:     historyPageURL(path, 1, 0, activity) + "#delivery-history",
		Current:    current,
		Rows:       rows,
	}
	byTarget := make(map[string]*deliveryDestinationView, len(current))
	for i := range current {
		target := &current[i]
		byTarget[target.Destination] = target
		if target.Progress.Status == model.DeliveryDelivered {
			view.Delivered++
		}
	}

	for _, entry := range entries {
		target := byTarget[entry.Destination]
		if target == nil || target.DesiredRevision != entry.Revision || target.Progress.Status != entry.Status {
			continue
		}
		target.recordAttempts(entry)
	}
	return view
}

// historyPageURL encodes selectors without interpolating unchecked query strings into links.
func historyPageURL(path string, page int, through int64, activity int) string {
	query := url.Values{}
	query.Set(historyPageParam, strconv.Itoa(page))

	if activity > 0 {
		query.Set(overviewPageParam, strconv.Itoa(activity))
	}
	if through > 0 {
		query.Set(historyThroughRevisionParam, strconv.FormatInt(through, 10))
	}

	return path + "?" + query.Encode()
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
	// LastAttempt is the latest known completion for the desired revision.
	LastAttempt *time.Time
	// Attempts is absent when the current revision is outside the history page.
	Attempts *int64
	// NextAttempt is the scheduled retry time, if any.
	NextAttempt *time.Time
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
		view.LastAttempt = entry.AcknowledgedAt
		view.NextAttempt = entry.NextAttemptAt
		if entry.Attempts != nil {
			view.recordAttempts(entry)
		}
		view.ExpiresAt = entry.ExpiresAt
		view.Progress = deliveryStatusView{
			Status: entry.Status,
			Known:  entry.Status.Valid(),
		}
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

// recordAttempts uses the last attempt number because the API may omit older attempts.
func (v *deliveryDestinationView) recordAttempts(delivery model.Delivery) {
	if len(delivery.Attempts) == 0 {
		if delivery.Status == model.DeliveryPending {
			v.Attempts = new(int64)
		}
		return
	}
	last := delivery.Attempts[len(delivery.Attempts)-1]
	v.Attempts = &last.Number
	v.LastAttempt = &last.At
}
