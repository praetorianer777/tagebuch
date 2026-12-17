package api

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	counts, err := s.Store.Counts(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, map[string]any{"counts": counts}, err)
}

// listEntries lists the user's own entries, or with scope=family the
// shared entries of everyone.
func (s *Server) listEntries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.Filter{Mood: q.Get("mood"), Query: q.Get("q"), Person: q.Get("person"),
		Relation: q.Get("relation"), Kind: q.Get("kind"),
		Topic: q.Get("topic"), Place: q.Get("place")}
	if q.Get("scope") == "family" {
		f.SharedOnly = true
	} else {
		f.UserID = userFrom(r).ID
	}
	if st := q.Get("status"); st != "" {
		f.Statuses = strings.Split(st, ",")
	}
	if fam := q.Get("family"); fam != "" {
		b := fam == "true"
		f.Family = &b
	}
	f.GoTreePending = q.Get("gotree") == "pending"
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	f.Offset, _ = strconv.Atoi(q.Get("offset"))
	list, err := s.Store.ListEntries(r.Context(), f)
	ownGoTreeOnly(list, userFrom(r).ID)
	s.respond(w, http.StatusOK, list, err)
}

var monthDay = regexp.MustCompile(`^(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`)

// answeredPrompts lists the story prompts the user answered, so the
// recorder can suggest others first.
func (s *Server) answeredPrompts(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.AnsweredPrompts(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, list, err)
}

// onThisDay lists the user's entries from the same calendar day in earlier
// years: day=MM-DD, year=YYYY and offset (minutes east of UTC) as the phone
// sees them.
func (s *Server) onThisDay(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	year, errY := strconv.Atoi(q.Get("year"))
	offset, errO := strconv.Atoi(q.Get("offset"))
	if !monthDay.MatchString(q.Get("day")) || errY != nil || errO != nil || offset < -16*60 || offset > 16*60 {
		writeError(w, http.StatusBadRequest, "invalid_day", "want day=MM-DD, year and offset in minutes")
		return
	}
	list, err := s.Store.OnThisDay(r.Context(), userFrom(r).ID, q.Get("day"), year, offset)
	s.respond(w, http.StatusOK, list, err)
}

// listPersons lists who is mentioned in the user's confirmed entries, or
// with scope=family in the shared entries of everyone.
func (s *Server) listPersons(w http.ResponseWriter, r *http.Request) {
	f := store.Filter{Statuses: []string{store.StatusConfirmed}}
	if r.URL.Query().Get("scope") == "family" {
		f.SharedOnly = true
	} else {
		f.UserID = userFrom(r).ID
	}
	list, err := s.Store.Persons(r.Context(), f)
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) correctPerson(w http.ResponseWriter, r *http.Request) {
	var in store.PersonCorrection
	if !decode(w, r, &in) {
		return
	}
	ids, err := s.Store.CorrectPerson(r.Context(), userFrom(r).ID, in)
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	// The journal files of confirmed entries carry the persons too.
	for _, id := range ids {
		e, err := s.Store.Entry(r.Context(), id)
		if err == nil && e.Status == store.StatusConfirmed {
			err = s.Archive.WriteMarkdown(e)
		}
		if err != nil {
			s.respond(w, 0, nil, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"changed": len(ids)})
}

func (s *Server) getEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := s.Store.EntryFor(r.Context(), id, userFrom(r).ID)
	if e.UserID != userFrom(r).ID {
		e.GoTree = nil
	}
	s.respond(w, http.StatusOK, e, err)
}

// Go's content sniffing reports WebM and MP4 as video; recordings are
// served back with the audio type so the browser picks an audio player.
var audioTypes = map[string]struct{ mime, ext string }{
	"video/webm":      {"audio/webm", ".webm"},
	"audio/webm":      {"audio/webm", ".webm"},
	"application/ogg": {"audio/ogg", ".ogg"},
	"audio/ogg":       {"audio/ogg", ".ogg"},
	"video/mp4":       {"audio/mp4", ".m4a"},
	"audio/mp4":       {"audio/mp4", ".m4a"},
	"audio/mpeg":      {"audio/mpeg", ".mp3"},
	"audio/wave":      {"audio/wav", ".wav"},
	"audio/wav":       {"audio/wav", ".wav"},
}

// sniffAudio identifies a recording by its first bytes.
//
// Go (following the WHATWG sniffing spec) only reports MP4 when one of the
// brands in the ftyp box starts with "mp4". M4A files written by iOS or
// ffmpeg often list only "M4A ", "isom" and "iso2", so every file that
// starts with an ftyp box is taken as MP4; Whisper reads them through
// ffmpeg either way.
func sniffAudio(head []byte) (t struct{ mime, ext string }, ok bool) {
	if len(head) >= 8 && string(head[4:8]) == "ftyp" {
		return audioTypes["audio/mp4"], true
	}
	sniffed := http.DetectContentType(head)
	if i := strings.IndexByte(sniffed, ';'); i >= 0 {
		sniffed = sniffed[:i]
	}
	t, ok = audioTypes[sniffed]
	return t, ok
}

var (
	errUnsupported = store.NewError(store.ErrInvalid, "unsupported_audio",
		"unsupported audio format: use WebM, Ogg, MP4/M4A, MP3 or WAV", nil)
	errRecordedAt = store.NewError(store.ErrInvalid, "invalid_recorded_at", "recordedAt: want RFC 3339", nil)
	errTwoFiles   = store.NewError(store.ErrInvalid, "one_recording", "only one recording per entry", nil)
)

func (s *Server) createEntry(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)
	r.Body = http.MaxBytesReader(w, r.Body, s.MaxUpload+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "expected_multipart", "expected multipart/form-data")
		return
	}
	in := store.NewEntry{UserID: user.ID, RecordedAt: time.Now()}
	haveFile := false
	// Fields must come before the file, whose name depends on recordedAt;
	// the web app sends them in that order.
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			s.uploadFailed(w, err, in.AudioPath)
			return
		}
		switch part.FormName() {
		case "clientId":
			v, _ := io.ReadAll(io.LimitReader(part, 100))
			in.ClientID = strings.TrimSpace(string(v))
		case "recordedAt":
			v, _ := io.ReadAll(io.LimitReader(part, 100))
			t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(v)))
			if err != nil {
				s.uploadFailed(w, errRecordedAt, in.AudioPath)
				return
			}
			in.RecordedAt = t
		case "prompt":
			v, _ := io.ReadAll(io.LimitReader(part, 4*store.MaxPrompt))
			in.Prompt = string(v)
		case "question":
			v, _ := io.ReadAll(io.LimitReader(part, 100))
			in.QuestionID, _ = strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
		case "duration":
			v, _ := io.ReadAll(io.LimitReader(part, 100))
			in.DurationSeconds, _ = strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
		case "audio":
			if haveFile {
				s.uploadFailed(w, errTwoFiles, in.AudioPath)
				return
			}
			rel, mime, err := s.saveAudio(part, user.Username, in.RecordedAt)
			if err != nil {
				s.uploadFailed(w, err, "")
				return
			}
			in.AudioPath, in.AudioMime, haveFile = rel, mime, true
		}
		part.Close()
	}
	if !haveFile {
		writeError(w, http.StatusBadRequest, "audio_missing", "audio missing")
		return
	}
	e, created, err := s.Store.CreateEntry(r.Context(), in)
	if err != nil || !created {
		_ = os.Remove(s.Archive.Path(in.AudioPath))
	}
	if err == nil && created {
		s.Wake()
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	s.respond(w, status, e, err)
}

func (s *Server) uploadFailed(w http.ResponseWriter, err error, savedAudio string) {
	if savedAudio != "" {
		_ = os.Remove(s.Archive.Path(savedAudio))
	}
	var tooLarge *http.MaxBytesError
	var coded *store.Error
	switch {
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "recording_too_large", "recording too large")
	case errors.Is(err, errUnsupported):
		writeCoded(w, http.StatusUnsupportedMediaType, errUnsupported)
	case errors.As(err, &coded):
		writeCoded(w, http.StatusBadRequest, coded)
	default:
		// The cause can name server paths; it goes to the log only.
		s.Log.Warn("upload failed", "err", err)
		writeError(w, http.StatusBadRequest, "upload_failed", "upload failed")
	}
}

func (s *Server) saveAudio(part io.Reader, username string, recorded time.Time) (rel, mime string, err error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(part, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", "", err
	}
	head = head[:n]
	t, ok := sniffAudio(head)
	if !ok {
		return "", "", errUnsupported
	}
	rel, err = s.Archive.SaveAudio(io.MultiReader(bytes.NewReader(head), part), username, recorded, t.ext)
	return rel, t.mime, err
}

func (s *Server) updateEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.EntryInput
	// A web app cached from before kind, period, places and topics existed
	// leaves them out; decoding over the stored values keeps them instead
	// of turning a memory into a diary entry and dropping its places.
	if old, err := s.Store.Entry(r.Context(), id); err == nil && old.UserID == userFrom(r).ID {
		in.Kind, in.Period, in.Places, in.Topics = old.Kind, old.Period, old.Places, old.Topics
	}
	if !decode(w, r, &in) {
		return
	}
	e, err := s.Store.UpdateEntry(r.Context(), id, userFrom(r).ID, in)
	if err == nil && e.Status == store.StatusConfirmed {
		err = s.Archive.WriteMarkdown(e)
	}
	s.respond(w, http.StatusOK, e, err)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := s.Store.Confirm(r.Context(), id, userFrom(r).ID)
	if err == nil {
		err = s.Archive.WriteMarkdown(e)
	}
	s.respond(w, http.StatusOK, e, err)
}

func (s *Server) process(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.Store.Requeue(r.Context(), id, userFrom(r).ID)
	var e store.Entry
	if err == nil {
		s.Wake()
		e, err = s.Store.Entry(r.Context(), id)
	}
	s.respond(w, http.StatusOK, e, err)
}

func (s *Server) retryFailed(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.RequeueFailed(r.Context(), userFrom(r).ID)
	if err == nil && n > 0 {
		s.Wake()
	}
	s.respond(w, http.StatusOK, map[string]int64{"requeued": n}, err)
}

func (s *Server) deleteEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := s.Store.DeleteEntry(r.Context(), id, userFrom(r).ID)
	if err == nil {
		if ferr := s.Archive.Remove(e); ferr != nil {
			s.Log.Warn("could not remove files of deleted entry", "entry", id, "err", ferr)
		}
	}
	s.respond(w, http.StatusOK, map[string]bool{"deleted": err == nil}, err)
}

func (s *Server) audio(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := s.Store.EntryFor(r.Context(), id, userFrom(r).ID)
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	f, err := os.Open(s.Archive.Path(e.AudioPath))
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	w.Header().Set("Content-Type", e.AudioMime)
	// no-store: a cached copy would be served without the access check, to
	// the next account on a shared phone or after the entry stops being shared.
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, "", info.ModTime(), f)
}
