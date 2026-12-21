package api

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/store"
)

type reminderResponse struct {
	PublicKey string `json:"publicKey"`
	Reminder  *struct {
		Time       string `json:"time"`
		SecondTime string `json:"secondTime"`
		TimeZone   string `json:"timeZone"`
	} `json:"reminder"`
}

func subscription(endpoint string) map[string]any {
	enc := base64.RawURLEncoding.EncodeToString
	p256dh := append([]byte{4}, make([]byte, 64)...)
	return map[string]any{"endpoint": endpoint,
		"keys": map[string]string{"p256dh": enc(p256dh), "auth": enc(make([]byte, 16))}}
}

func reminderInput(endpoint, at, zone string) map[string]any {
	return map[string]any{"subscription": subscription(endpoint), "time": at, "timeZone": zone,
		"title": "Tagebuch", "body": "How was your day?"}
}

func reminderPath(endpoint string) string {
	return "/api/me/reminder?endpoint=" + url.QueryEscape(endpoint)
}

func TestReminderEndpoints(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	phone := "https://fcm.googleapis.com/fcm/send/abc"
	tablet := "https://updates.push.services.mozilla.com/wpush/v2/xyz"

	var got reminderResponse
	admin.call("GET", "/api/me/reminder", nil, http.StatusOK, &got)
	if got.PublicKey != "BTestKey" || got.Reminder != nil {
		t.Fatalf("without endpoint: %+v", got)
	}
	admin.call("GET", reminderPath(phone), nil, http.StatusOK, &got)
	if got.Reminder != nil {
		t.Fatalf("before turning on: %+v", got.Reminder)
	}

	admin.call("PUT", "/api/me/reminder", reminderInput(phone, "20:00", "Europe/Berlin"), http.StatusOK, &got)
	admin.call("PUT", "/api/me/reminder", reminderInput(tablet, "07:15", "America/New_York"), http.StatusOK, nil)
	admin.call("GET", reminderPath(phone), nil, http.StatusOK, &got)
	if got.Reminder == nil || got.Reminder.Time != "20:00" || got.Reminder.TimeZone != "Europe/Berlin" {
		t.Fatalf("phone: %+v", got.Reminder)
	}
	admin.call("PUT", "/api/me/reminder", reminderInput(phone, "21:30", "Europe/Berlin"), http.StatusOK, nil)
	admin.call("GET", reminderPath(phone), nil, http.StatusOK, &got)
	if got.Reminder == nil || got.Reminder.Time != "21:30" {
		t.Fatalf("phone after change: %+v", got.Reminder)
	}
	both := reminderInput(phone, "08:00", "Europe/Berlin")
	both["secondTime"] = "20:00"
	admin.call("PUT", "/api/me/reminder", both, http.StatusOK, nil)
	admin.call("GET", reminderPath(phone), nil, http.StatusOK, &got)
	if got.Reminder == nil || got.Reminder.Time != "08:00" || got.Reminder.SecondTime != "20:00" {
		t.Fatalf("phone with two times: %+v", got.Reminder)
	}

	admin.call("POST", "/api/users", store.UserInput{Username: "oma", Password: "kuchen123"}, http.StatusCreated, nil)
	oma := e.login("oma", "kuchen123")
	oma.call("GET", reminderPath(tablet), nil, http.StatusOK, &got)
	if got.Reminder != nil {
		t.Fatal("another account sees the admin's reminder")
	}
	oma.call("DELETE", reminderPath(tablet), nil, http.StatusOK, nil)
	admin.call("GET", reminderPath(tablet), nil, http.StatusOK, &got)
	if got.Reminder == nil {
		t.Fatal("another account turned the admin's reminder off")
	}

	admin.call("DELETE", reminderPath(phone), nil, http.StatusOK, &got)
	if got.Reminder != nil {
		t.Fatalf("delete answered %+v", got.Reminder)
	}
	admin.call("GET", reminderPath(phone), nil, http.StatusOK, &got)
	if got.Reminder != nil {
		t.Fatal("reminder still there after delete")
	}
	admin.call("DELETE", reminderPath(phone), nil, http.StatusOK, nil)
	admin.call("GET", reminderPath(tablet), nil, http.StatusOK, &got)
	if got.Reminder == nil {
		t.Fatal("deleting one device's reminder removed another")
	}

	// The same browser, now used by another account, moves to that account.
	oma.call("PUT", "/api/me/reminder", reminderInput(tablet, "19:00", "Europe/Berlin"), http.StatusOK, nil)
	admin.call("GET", reminderPath(tablet), nil, http.StatusOK, &got)
	if got.Reminder != nil {
		t.Fatal("device still reminds the previous account")
	}
}

func TestReminderValidation(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	ok := "https://web.push.apple.com/QGx"
	for name, in := range map[string]map[string]any{
		"http endpoint":     reminderInput("http://push.example.com/x", "20:00", "Europe/Berlin"),
		"loopback endpoint": reminderInput("https://127.0.0.1:8443/x", "20:00", "Europe/Berlin"),
		"private endpoint":  reminderInput("https://[fd00::1]/x", "20:00", "Europe/Berlin"),
		"localhost":         reminderInput("https://localhost/x", "20:00", "Europe/Berlin"),
		"time":              reminderInput(ok, "24:00", "Europe/Berlin"),
		"time format":       reminderInput(ok, "8:00", "Europe/Berlin"),
		"time zone":         reminderInput(ok, "20:00", "Mars/Olympus"),
		"empty time zone":   reminderInput(ok, "20:00", ""),
		"second time": func() map[string]any {
			in := reminderInput(ok, "20:00", "UTC")
			in["secondTime"] = "8 Uhr"
			return in
		}(),
		"no title": func() map[string]any {
			in := reminderInput(ok, "20:00", "UTC")
			in["title"] = " "
			return in
		}(),
		"long body": func() map[string]any {
			in := reminderInput(ok, "20:00", "UTC")
			in["body"] = strings.Repeat("x", 301)
			return in
		}(),
		"keys": func() map[string]any {
			in := reminderInput(ok, "20:00", "UTC")
			in["subscription"] = map[string]any{"endpoint": ok, "keys": map[string]string{"p256dh": "abc", "auth": "def"}}
			return in
		}(),
	} {
		t.Run(name, func(t *testing.T) {
			admin.call("PUT", "/api/me/reminder", in, http.StatusBadRequest, nil)
		})
	}
	e.client().call("GET", "/api/me/reminder", nil, http.StatusUnauthorized, nil)
	e.client().call("PUT", "/api/me/reminder", reminderInput(ok, "20:00", "UTC"), http.StatusUnauthorized, nil)
}
