package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/praetorianer777/tagebuch/internal/push"
	"github.com/praetorianer777/tagebuch/internal/store"
)

type reminderState struct {
	PublicKey string          `json:"publicKey"`
	Reminder  *store.Reminder `json:"reminder"`
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) getReminder(w http.ResponseWriter, r *http.Request) {
	state := reminderState{PublicKey: s.VAPIDPublicKey}
	if endpoint := r.URL.Query().Get("endpoint"); endpoint != "" {
		rem, err := s.Store.ReminderFor(r.Context(), userFrom(r).ID, endpoint)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			s.respond(w, 0, nil, err)
			return
		}
		if err == nil {
			state.Reminder = &rem
		}
	}
	writeJSON(w, http.StatusOK, state)
}

// publicHost refuses push endpoints on loopback or private addresses, so
// the server cannot be made to post to the local network.
func publicHost(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && host != "" && host != "localhost" && !strings.HasSuffix(host, ".localhost") && net.ParseIP(host) == nil
}

func (s *Server) putReminder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Subscription struct {
			Endpoint string `json:"endpoint"`
			Keys     struct {
				P256dh string `json:"p256dh"`
				Auth   string `json:"auth"`
			} `json:"keys"`
		} `json:"subscription"`
		Time        string `json:"time"`
		SecondTime  string `json:"secondTime"`
		TimeZone    string `json:"timeZone"`
		Title       string `json:"title"`
		Body        string `json:"body"`
		MorningBody string `json:"morningBody"`
		// QuestionTitle heads notifications of questions from the family.
		QuestionTitle string `json:"questionTitle"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !publicHost(in.Subscription.Endpoint) {
		writeError(w, http.StatusBadRequest, "push_endpoint", "the push endpoint must be a public https URL")
		return
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	rem, err := s.Store.SaveReminder(r.Context(), store.Reminder{
		Endpoint:      in.Subscription.Endpoint,
		UserID:        userFrom(r).ID,
		P256dh:        in.Subscription.Keys.P256dh,
		Auth:          in.Subscription.Keys.Auth,
		Time:          in.Time,
		SecondTime:    in.SecondTime,
		TimeZone:      in.TimeZone,
		Origin:        scheme + "://" + r.Host,
		Title:         strings.TrimSpace(in.Title),
		Body:          strings.TrimSpace(in.Body),
		MorningBody:   strings.TrimSpace(in.MorningBody),
		QuestionTitle: strings.TrimSpace(in.QuestionTitle),
		LastSlot:      push.InitialSlot(s.now(), in.TimeZone, in.Time, in.SecondTime),
	})
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, reminderState{PublicKey: s.VAPIDPublicKey, Reminder: &rem})
}

func (s *Server) deleteReminder(w http.ResponseWriter, r *http.Request) {
	err := s.Store.DeleteReminder(r.Context(), userFrom(r).ID, r.URL.Query().Get("endpoint"))
	s.respond(w, http.StatusOK, reminderState{PublicKey: s.VAPIDPublicKey}, err)
}
