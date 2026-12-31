package endpoint

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gi8lino/keycloak-warden/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReviewHistory(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	first := model.ActivityEvent{At: at, Kind: model.TimelineAttempt, Action: "succeeded", Destination: "receiver", Revision: 3, Attempt: 1}
	second := first
	second.Destination = "secondary"
	second.At = at.Add(time.Millisecond)
	previous := first
	previous.At = at.Add(-time.Second)
	review := model.Review{Timeline: model.ActivityPage{Items: []model.ActivityEvent{second, first, previous}}}

	t.Run("groups identical outcomes by second and UTC date", func(t *testing.T) {
		days := reviewHistory(review)
		require.Len(t, days, 2)
		require.Len(t, days[0].Entries, 1)
		assert.Equal(t, []string{"secondary", "receiver"}, days[0].Entries[0].Names)
		assert.Equal(t, "30 Dec 2026", days[1].Date)
		assertPageViewRenders(t, "review", reviewView{Review: review, Days: days}, "secondary, receiver")
	})
	t.Run("keeps distinct revisions separate", func(t *testing.T) {
		other := first
		other.Revision++
		result := reviewHistory(model.Review{Timeline: model.ActivityPage{Items: []model.ActivityEvent{second, other}}})
		require.Len(t, result[0].Entries, 2)
	})
	t.Run("a grouped attempt supersedes an older failure at the same destination", func(t *testing.T) {
		t.Parallel()

		failed := second
		failed.Action = "failed"
		failed.At = at.Add(-time.Minute)
		ban := &model.BanDetails{
			CurrentDeliveries: []model.Delivery{{
				Destination: second.Destination,
				Revision:    second.Revision,
				Status:      model.DeliveryExhausted,
			}},
		}
		days := reviewHistory(model.Review{
			Ban:      ban,
			Timeline: model.ActivityPage{Items: []model.ActivityEvent{first, second, failed}},
		})

		require.Len(t, days, 2)
		require.Len(t, days[0].Entries[0].Names, 2)
		assert.False(t, days[1].Entries[0].Retry)
	})

	t.Run("offers retry only for the latest failure of an exhausted revision", func(t *testing.T) {
		failed := first
		failed.Action = "failed"
		old := failed
		old.Revision--
		ban := &model.BanDetails{State: "active", CurrentDeliveries: []model.Delivery{{Destination: "receiver", Revision: 3, Status: model.DeliveryExhausted}}}
		data := model.Review{Ban: ban, Timeline: model.ActivityPage{Items: []model.ActivityEvent{failed, failed, old}}}
		days := reviewHistory(data)
		require.Len(t, days[0].Entries, 3)
		assert.True(t, days[0].Entries[0].Retry)
		assert.False(t, days[0].Entries[1].Retry)
		assert.False(t, days[0].Entries[2].Retry)
		assertPageViewRenders(t, "review", reviewView{Review: data, Days: days, Action: "Release ban", Targets: currentDeliveryViews(ban.Record)}, "Confirm release")
	})
}

func TestFinishBanAction(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodPost, "/bans", nil)
	w := httptest.NewRecorder()
	finishBanAction(&Pages{}, w, req, "/?notice=ban-created")
	assert.Equal(t, http.StatusSeeOther, w.Code)
	req.Header.Set("X-Warden-Review", "1")
	w = httptest.NewRecorder()
	finishBanAction(&Pages{}, w, req, "/?notice=ban-created")
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Empty(t, w.Header().Get("Location"))
}
