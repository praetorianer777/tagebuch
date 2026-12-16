// Package push sends the daily reminder to record, and questions from the
// family, as Web Push notifications (RFC 8291 encryption, RFC 8292 VAPID).
package push

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/praetorianer777/tagebuch/internal/store"
)

// GenerateKeys creates a new VAPID key pair.
func GenerateKeys() (store.VAPIDKeys, error) {
	private, public, err := webpush.GenerateVAPIDKeys()
	return store.VAPIDKeys{Public: public, Private: private}, err
}

const (
	dayLayout  = "2006-01-02"
	timeLayout = "15:04"
)

// InitialDay is the LastDay for a reminder saved at now: today when its
// time has already passed there, so that turning it on in the evening does
// not send it right away.
func InitialDay(now time.Time, timeZone, at string) string {
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return ""
	}
	local := now.In(loc)
	if local.Format(timeLayout) >= at {
		return local.Format(dayLayout)
	}
	return ""
}

// Reminders sends each device its reminder once a day at its local time.
type Reminders struct {
	Store  *store.Store
	Keys   store.VAPIDKeys
	Client *http.Client
	Log    *slog.Logger
	Now    func() time.Time
	// Interval is how often to look for due reminders.
	Interval time.Duration
}

// Run sends due reminders until ctx ends.
func (r *Reminders) Run(ctx context.Context) {
	t := time.NewTicker(r.Interval)
	defer t.Stop()
	for {
		if err := r.Tick(ctx); err != nil && ctx.Err() == nil {
			r.Log.Error("reminders", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick sends every reminder that is due now and has not been handled today.
// A user who already recorded something that day gets none.
func (r *Reminders) Tick(ctx context.Context) error {
	list, err := r.Store.Reminders(ctx)
	if err != nil {
		return err
	}
	now := r.Now()
	for _, rem := range list {
		loc, err := time.LoadLocation(rem.TimeZone)
		if err != nil {
			r.Log.Warn("reminder with unknown time zone", "zone", rem.TimeZone, "err", err)
			continue
		}
		local := now.In(loc)
		day := local.Format(dayLayout)
		// String comparison: a zone change to the west must not send the
		// reminder of a day that was already handled a second time.
		if rem.LastDay >= day || local.Format(timeLayout) < rem.Time {
			continue
		}
		y, m, d := local.Date()
		recorded, err := r.Store.RecordedBetween(ctx, rem.UserID, time.Date(y, m, d, 0, 0, 0, 0, loc),
			time.Date(y, m, d+1, 0, 0, 0, 0, loc))
		if err != nil {
			return err
		}
		if !recorded {
			gone, err := r.send(ctx, rem, notification{Title: rem.Title, Body: rem.Body, URL: "/", Tag: "reminder"},
				// A reminder delivered hours late is pointless.
				4*60*60, "reminder")
			if gone {
				r.Log.Info("push subscription gone, removed", "user", rem.UserID)
				if err := r.Store.RemoveSubscription(ctx, rem.Endpoint); err != nil {
					return err
				}
				continue
			}
			// Failures are not retried the same day: a push service that is
			// down or throttling should not get a request every minute.
			if err != nil {
				r.Log.Warn("sending reminder failed", "user", rem.UserID, "err", err)
			}
		}
		if err := r.Store.MarkReminded(ctx, rem.Endpoint, day); err != nil {
			return err
		}
	}
	return nil
}

// Asked tells every device of the question's recipient that has the
// reminder on. It runs after the question is saved, so failures are only
// logged.
func (r *Reminders) Asked(ctx context.Context, q store.Question) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	list, err := r.Store.RemindersOf(ctx, q.To.ID)
	if err != nil {
		r.Log.Error("question push", "err", err)
		return
	}
	n := notification{
		Body: q.From.DisplayName + ": " + shorten(q.Text, 200),
		URL:  "/?question=" + strconv.FormatInt(q.ID, 10),
		Tag:  "question-" + strconv.FormatInt(q.ID, 10),
	}
	for _, rem := range list {
		n.Title = rem.QuestionTitle
		// A question keeps for a week; the topic lets a later one not
		// replace it while the device is offline.
		gone, err := r.send(ctx, rem, n, 7*24*60*60, "q"+strconv.FormatInt(q.ID, 10))
		switch {
		case gone:
			r.Log.Info("push subscription gone, removed", "user", rem.UserID)
			if err := r.Store.RemoveSubscription(ctx, rem.Endpoint); err != nil {
				r.Log.Error("question push", "err", err)
			}
		case err != nil:
			r.Log.Warn("sending question failed", "user", rem.UserID, "err", err)
		}
	}
}

func shorten(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}

// notification is what the service worker shows.
type notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

// send delivers one notification to a device; gone reports that the push
// service no longer knows the subscription.
func (r *Reminders) send(ctx context.Context, rem store.Reminder, n notification, ttl int, topic string) (gone bool,
	err error,
) {
	payload, err := json.Marshal(n)
	if err != nil {
		return false, err
	}
	res, err := webpush.SendNotificationWithContext(ctx, payload,
		&webpush.Subscription{Endpoint: rem.Endpoint, Keys: webpush.Keys{P256dh: rem.P256dh, Auth: rem.Auth}},
		&webpush.Options{
			HTTPClient:      r.Client,
			Subscriber:      subscriber(rem.Origin),
			VAPIDPublicKey:  r.Keys.Public,
			VAPIDPrivateKey: r.Keys.Private,
			TTL:             ttl,
			Urgency:         webpush.UrgencyNormal,
			Topic:           topic,
		})
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return true, nil
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return false, nil
	default:
		return false, fmt.Errorf("push service: %s: %s", res.Status, strings.TrimSpace(string(body)))
	}
}

// subscriber is the VAPID contact. Apple's push service only accepts an
// https URL or a mailto address, and the app's own address is the one
// thing the server knows for sure.
func subscriber(origin string) string {
	if strings.HasPrefix(origin, "https://") {
		return origin
	}
	return "tagebuch@localhost"
}
