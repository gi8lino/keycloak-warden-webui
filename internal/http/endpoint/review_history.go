package endpoint

import (
	"slices"
	"time"

	"github.com/gi8lino/keycloak-warden/pkg/model"
)

// reviewDay contains the visible portion of one UTC day.
type reviewDay struct {
	// Date labels the group in the timeline.
	Date string
	// Entries retain the API's newest-first ordering.
	Entries []reviewEntry
}

// reviewEntry combines adjacent, equivalent events at different destinations.
type reviewEntry struct {
	// ActivityEvent supplies the first event shown in this entry.
	model.ActivityEvent
	// Category selects the corresponding history filter.
	Category string
	// Names lists destinations sharing this outcome.
	Names []string
	// DeliveryState identifies the action on matching delivery attempts.
	DeliveryState model.DecisionState
	// ReplacedBy identifies the revision that superseded this delivery.
	ReplacedBy int64
	// Retry allows requeueing the current exhausted delivery.
	Retry bool
}

// reviewCategory maps persisted event kinds to the four operator filters.
func reviewCategory(kind model.TimelineKind) string {
	switch kind {
	case model.TimelineSource, model.TimelineDecision:
		return "decisions"
	case model.TimelineIncident:
		return "incidents"
	case model.TimelineNotification:
		return "notifications"
	default:
		return "enforcement"
	}
}

// matches compares the displayed second and all event details except destination.
func (e reviewEntry) matches(event model.ActivityEvent) bool {
	// Failed attempts keep their own row and retry control.
	if e.Retry || event.Action == "failed" {
		return false
	}

	if event.Destination == "" || len(e.Names) == 0 || slices.Contains(e.Names, event.Destination) {
		return false
	}
	previous := e.ActivityEvent
	if previous.At.Unix() != event.At.Unix() || !equalDeadline(previous.ExpiresAt, event.ExpiresAt) {
		return false
	}
	previous.At = event.At
	previous.ExpiresAt = event.ExpiresAt
	previous.Destination = event.Destination
	return previous == event
}

// equalDeadline distinguishes absent source deadlines from timed bans.
func equalDeadline(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// reviewHistory groups one server page without combining unrelated records.
func reviewHistory(review model.Review) []reviewDay {
	var days []reviewDay
	exhausted := exhaustedRevisions(review.Ban)

	for _, event := range review.Timeline.Items {
		event.At = event.At.UTC()
		date := event.At.Format("2 Jan 2006")
		if len(days) == 0 || days[len(days)-1].Date != date {
			days = append(days, reviewDay{Date: date})
		}
		day := &days[len(days)-1]
		// Consume retry eligibility before grouping so a merged attempt still counts.
		retry := false
		if event.Kind == model.TimelineAttempt && event.Revision > 0 && exhausted[event.Destination] == event.Revision {
			retry = event.Action == "failed"
			delete(exhausted, event.Destination)
		}

		if n := len(day.Entries); n > 0 && day.Entries[n-1].matches(event) {
			last := &day.Entries[n-1]
			last.Names = append(last.Names, event.Destination)
			continue
		}
		entry := reviewEntry{ActivityEvent: event, Category: reviewCategory(event.Kind), Retry: retry}
		if event.Destination != "" {
			entry.Names = []string{event.Destination}
		}
		day.Entries = append(day.Entries, entry)
	}
	return days
}

// exhaustedRevisions indexes the current delivery revisions eligible for retry.
func exhaustedRevisions(ban *model.BanDetails) map[string]int64 {
	if ban == nil {
		return nil
	}

	exhausted := make(map[string]int64)
	for _, delivery := range ban.CurrentDeliveries {
		if delivery.Status == model.DeliveryExhausted {
			exhausted[delivery.Destination] = delivery.Revision
		}
	}
	return exhausted
}
