package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/store"
)

type device struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newDevice(t *testing.T) device {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return device{key: key, auth: auth}
}

// decrypt undoes RFC 8291 aes128gcm the way the browser does.
func (d device) decrypt(t *testing.T, body []byte) []byte {
	t.Helper()
	salt, rs, idLen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	serverPub, ciphertext := body[21:21+idLen], body[21+idLen:]
	if rs < 18 {
		t.Fatalf("record size %d", rs)
	}
	pub, err := ecdh.P256().NewPublicKey(serverPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := d.key.ECDH(pub)
	if err != nil {
		t.Fatal(err)
	}
	info := "WebPush: info\x00" + string(d.key.PublicKey().Bytes()) + string(serverPub)
	ikm, _ := hkdf.Key(sha256.New, shared, d.auth, info, 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	plain = bytes.TrimRight(plain, "\x00")
	if len(plain) == 0 || plain[len(plain)-1] != 2 {
		t.Fatalf("no last-record delimiter in %q", plain)
	}
	return plain[:len(plain)-1]
}

type pushed struct {
	path    string
	headers http.Header
	body    []byte
}

type fixture struct {
	t       *testing.T
	st      *store.Store
	r       *Reminders
	now     time.Time
	srv     *httptest.Server
	mu      sync.Mutex
	pushes  []pushed
	status  map[string]int
	devices map[string]device
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	conn, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	if _, err := st.CreateFirstAdmin(context.Background(), "admin", "geheim123"); err != nil {
		t.Fatal(err)
	}
	keys, err := GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, st: st, status: map[string]int{}, devices: map[string]device{}}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.pushes = append(f.pushes, pushed{path: r.URL.Path, headers: r.Header.Clone(), body: body})
		if code := f.status[r.URL.Path]; code != 0 {
			w.WriteHeader(code)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(f.srv.Close)
	f.r = &Reminders{Store: st, Keys: keys, Client: f.srv.Client(), Now: func() time.Time { return f.now },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Interval: time.Minute}
	return f
}

func (f *fixture) subscribe(name, at, zone string, second ...string) {
	f.t.Helper()
	d := newDevice(f.t)
	at2 := strings.Join(second, "")
	f.devices["/"+name] = d
	enc := base64.RawURLEncoding.EncodeToString
	_, err := f.st.SaveReminder(context.Background(), store.Reminder{
		Endpoint: f.srv.URL + "/" + name, UserID: 1, P256dh: enc(d.key.PublicKey().Bytes()), Auth: enc(d.auth),
		Time: at, SecondTime: at2, MorningBody: "Was steht an?", TimeZone: zone, Origin: "https://tagebuch.example.org", Title: "Tagebuch", Body: "Wie war dein Tag?",
		QuestionTitle: "Eine Frage für dich", LastSlot: InitialSlot(f.now, zone, at, at2),
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

// tick runs one round at the given UTC time and returns the paths pushed to.
func (f *fixture) tick(utc string) []string {
	f.t.Helper()
	now, err := time.Parse(time.RFC3339, utc)
	if err != nil {
		f.t.Fatal(err)
	}
	f.now = now
	f.mu.Lock()
	f.pushes = nil
	f.mu.Unlock()
	if err := f.r.Tick(context.Background()); err != nil {
		f.t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	paths := []string{}
	for _, p := range f.pushes {
		paths = append(paths, p.path)
	}
	return paths
}

func (f *fixture) endpoints() []string {
	f.t.Helper()
	list, err := f.st.Reminders(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	out := []string{}
	for _, r := range list {
		out = append(out, strings.TrimPrefix(r.Endpoint, f.srv.URL))
	}
	return out
}

func equal(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
}

func TestRemindersFollowLocalTimeOncePerDay(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	f.subscribe("berlin", "20:00", "Europe/Berlin")
	f.subscribe("newyork", "20:00", "America/New_York")
	f.subscribe("tokyo", "07:30", "Asia/Tokyo")

	equal(t, "before any reminder time", f.tick("2026-12-11T18:59:00Z"), nil)
	equal(t, "20:00 in Berlin", f.tick("2026-12-11T19:00:00Z"), []string{"/berlin"})
	equal(t, "Berlin again the same evening", f.tick("2026-12-11T21:30:00Z"), nil)
	equal(t, "07:30 in Tokyo", f.tick("2026-12-11T22:30:00Z"), []string{"/tokyo"})
	equal(t, "20:00 in New York", f.tick("2026-12-12T01:00:00Z"), []string{"/newyork"})
	equal(t, "next day in Berlin", f.tick("2026-12-12T19:00:30Z"), []string{"/berlin"})
}

func TestReminderAtATimeSkippedByDaylightSaving(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2027, 3, 27, 12, 0, 0, 0, time.UTC)
	f.subscribe("berlin", "02:30", "Europe/Berlin")
	// On 28 March 2027 Berlin clocks jump from 02:00 to 03:00.
	equal(t, "01:59 local", f.tick("2027-03-28T00:59:00Z"), nil)
	equal(t, "03:00 local", f.tick("2027-03-28T01:00:00Z"), []string{"/berlin"})
}

func TestReminderTurnedOnAfterItsTimeWaitsForTomorrow(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	f.subscribe("berlin", "20:00", "Europe/Berlin")
	equal(t, "same evening", f.tick("2026-12-11T20:01:00Z"), nil)
	equal(t, "next evening", f.tick("2026-12-12T19:00:00Z"), []string{"/berlin"})
}

func TestReminderPayloadIsEncryptedAndSigned(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	f.subscribe("berlin", "20:00", "Europe/Berlin")
	f.tick("2026-12-11T19:00:00Z")
	if len(f.pushes) != 1 {
		t.Fatalf("pushes: %d", len(f.pushes))
	}
	p := f.pushes[0]
	if p.headers.Get("Content-Encoding") != "aes128gcm" || p.headers.Get("TTL") == "" {
		t.Errorf("headers: %v", p.headers)
	}
	auth := p.headers.Get("Authorization")
	if !strings.HasPrefix(auth, "vapid t=") || !strings.HasSuffix(auth, ", k="+f.r.Keys.Public) {
		t.Errorf("authorization: %q", auth)
	}
	var claims struct {
		Aud string `json:"aud"`
		Sub string `json:"sub"`
	}
	jwt := strings.Split(strings.TrimSuffix(strings.TrimPrefix(auth, "vapid t="), ", k="+f.r.Keys.Public), ".")
	raw, _ := base64.RawURLEncoding.DecodeString(jwt[1])
	if err := json.Unmarshal(raw, &claims); err != nil || claims.Aud != f.srv.URL ||
		claims.Sub != "https://tagebuch.example.org" {
		t.Errorf("claims %s: %v", raw, err)
	}
	var msg map[string]string
	if err := json.Unmarshal(f.devices["/berlin"].decrypt(t, p.body), &msg); err != nil {
		t.Fatal(err)
	}
	if msg["title"] != "Tagebuch" || msg["body"] != "Wie war dein Tag?" || msg["url"] != "/" {
		t.Errorf("payload: %v", msg)
	}
}

func TestNoReminderAfterRecordingThatDay(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	f.subscribe("berlin", "20:00", "Europe/Berlin")
	// 00:30 in Berlin on the 12th, still the 11th in UTC.
	if _, _, err := f.st.CreateEntry(context.Background(), store.NewEntry{UserID: 1,
		RecordedAt: time.Date(2026, 12, 11, 23, 30, 0, 0, time.UTC), AudioPath: "a.webm", AudioMime: "audio/webm",
	}); err != nil {
		t.Fatal(err)
	}
	equal(t, "Berlin on the 11th, nothing recorded yet that day", f.tick("2026-12-11T19:00:00Z"), []string{"/berlin"})
	equal(t, "Berlin on the 12th, recorded after midnight", f.tick("2026-12-12T19:00:00Z"), nil)
	equal(t, "later that evening", f.tick("2026-12-12T21:00:00Z"), nil)
}

func TestTwoRemindersADay(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	f.subscribe("berlin", "20:00", "Europe/Berlin", "08:00")
	equal(t, "morning already over when turned on", f.tick("2026-12-11T12:01:00Z"), nil)
	equal(t, "first evening", f.tick("2026-12-11T19:00:00Z"), []string{"/berlin"})
	equal(t, "after midnight", f.tick("2026-12-12T00:30:00Z"), nil)

	equal(t, "morning", f.tick("2026-12-12T07:00:00Z"), []string{"/berlin"})
	var msg map[string]string
	if err := json.Unmarshal(f.devices["/berlin"].decrypt(t, f.pushes[0].body), &msg); err != nil {
		t.Fatal(err)
	}
	if msg["body"] != "Was steht an?" {
		t.Errorf("morning text: %v", msg)
	}
	record := func(at time.Time) {
		t.Helper()
		if _, _, err := f.st.CreateEntry(context.Background(), store.NewEntry{UserID: 1, RecordedAt: at,
			AudioPath: at.Format("150405") + ".webm", AudioMime: "audio/webm"}); err != nil {
			t.Fatal(err)
		}
	}
	record(time.Date(2026, 12, 12, 7, 5, 0, 0, time.UTC))
	equal(t, "morning only once", f.tick("2026-12-12T07:06:00Z"), nil)
	equal(t, "evening despite the morning's recording", f.tick("2026-12-12T19:00:00Z"), []string{"/berlin"})

	record(time.Date(2026, 12, 13, 17, 0, 0, 0, time.UTC))
	equal(t, "only the latest after an outage, and none right after recording", f.tick("2026-12-13T19:00:00Z"), nil)
	equal(t, "later that evening", f.tick("2026-12-13T22:00:00Z"), nil)
}

func TestGoneSubscriptionsAreRemoved(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	f.subscribe("gone", "20:00", "Europe/Berlin")
	f.subscribe("unknown", "20:00", "Europe/Berlin")
	f.subscribe("broken", "20:00", "Europe/Berlin")
	f.subscribe("fine", "20:00", "Europe/Berlin")
	f.status["/gone"] = http.StatusGone
	f.status["/unknown"] = http.StatusNotFound
	f.status["/broken"] = http.StatusInternalServerError

	equal(t, "pushed", f.tick("2026-12-11T19:00:00Z"), []string{"/broken", "/fine", "/gone", "/unknown"})
	equal(t, "left", f.endpoints(), []string{"/broken", "/fine"})
	equal(t, "failures are not retried the same day", f.tick("2026-12-11T19:01:00Z"), nil)
}

func TestQuestionsGoToTheRecipientsDevices(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	f.subscribe("phone", "20:00", "Europe/Berlin")
	f.subscribe("gone", "20:00", "Europe/Berlin")
	f.status["/gone"] = http.StatusGone
	other, err := f.st.CreateUser(context.Background(), store.UserInput{Username: "oma", DisplayName: "Oma",
		Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}
	d := newDevice(t)
	f.devices["/oma"] = d
	enc := base64.RawURLEncoding.EncodeToString
	if _, err := f.st.SaveReminder(context.Background(), store.Reminder{Endpoint: f.srv.URL + "/oma",
		UserID: other.ID, P256dh: enc(d.key.PublicKey().Bytes()), Auth: enc(d.auth), Time: "20:00",
		TimeZone: "Europe/Berlin", Origin: "https://tagebuch.example.org", Title: "Tagebuch", Body: "Na?",
	}); err != nil {
		t.Fatal(err)
	}

	f.r.Asked(context.Background(), store.Question{ID: 7, From: store.Member{ID: other.ID, DisplayName: "Oma"},
		To: store.Member{ID: 1}, Text: "Wie war dein erster Schultag?"})

	paths := []string{}
	for _, p := range f.pushes {
		paths = append(paths, p.path)
	}
	equal(t, "pushed", paths, []string{"/gone", "/phone"})
	equal(t, "left", f.endpoints(), []string{"/oma", "/phone"})
	var msg map[string]string
	if err := json.Unmarshal(f.devices["/phone"].decrypt(t, f.pushes[1].body), &msg); err != nil {
		t.Fatal(err)
	}
	if msg["title"] != "Eine Frage für dich" || msg["body"] != "Oma: Wie war dein erster Schultag?" ||
		msg["url"] != "/?question=7" || msg["tag"] != "question-7" {
		t.Errorf("payload: %v", msg)
	}
	if got := f.pushes[1].headers.Get("TTL"); got != "604800" {
		t.Errorf("TTL %s", got)
	}
}

func TestShorten(t *testing.T) {
	if got := shorten("Wie war dein erster Schultag?", 10); got != "Wie war d…" {
		t.Errorf("shorten: %q", got)
	}
	if got := shorten("Schultag", 8); got != "Schultag" {
		t.Errorf("shorten: %q", got)
	}
}

func TestInitialSlot(t *testing.T) {
	now := time.Date(2026, 12, 11, 22, 30, 0, 0, time.UTC)
	for _, c := range []struct{ zone, at, want string }{
		{"Europe/Berlin", "23:45", ""},
		{"Europe/Berlin", "23:30", "2026-12-11 23:30"},
		{"Asia/Tokyo", "07:00", "2026-12-12 07:00"},
		{"America/Los_Angeles", "15:00", ""},
		{"America/Los_Angeles", "14:00", "2026-12-11 14:00"},
		{"Nowhere/Else", "15:00", ""},
	} {
		if got := InitialSlot(now, c.zone, c.at); got != c.want {
			t.Errorf("InitialSlot(%s, %s) = %q, want %q", c.zone, c.at, got, c.want)
		}
	}
}

func TestVAPIDKeysAreKeptOnRestart(t *testing.T) {
	f := newFixture(t)
	first, _ := GenerateKeys()
	second, _ := GenerateKeys()
	got1, err := f.st.EnsureVAPIDKeys(context.Background(), first)
	if err != nil {
		t.Fatal(err)
	}
	got2, err := f.st.EnsureVAPIDKeys(context.Background(), second)
	if err != nil {
		t.Fatal(err)
	}
	if got1 != first || got2 != first {
		t.Fatalf("keys changed: %v, %v", got1, got2)
	}
}
