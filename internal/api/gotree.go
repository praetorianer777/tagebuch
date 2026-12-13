package api

import (
	"context"
	"net/http"
	"time"

	"github.com/praetorianer777/tagebuch/internal/bridge"
	"github.com/praetorianer777/tagebuch/internal/store"
)

// GoTree answers within these limits; a send includes the upload of the
// recording.
const (
	goTreeLookup = 2 * time.Minute
	goTreeSend   = 15 * time.Minute
)

func (s *Server) myGoTree(w http.ResponseWriter, r *http.Request) {
	me, err := s.Bridge.Me(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, me, err)
}

func (s *Server) setGoTreePerson(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PersonID int64 `json:"personId"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.PersonID <= 0 {
		writeError(w, http.StatusBadRequest, "gotree_unknown_person", "there is no such person in GoTree")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), goTreeLookup)
	defer cancel()
	me, err := s.Bridge.SetMe(ctx, userFrom(r).ID, in.PersonID)
	s.respond(w, http.StatusOK, me, err)
}

func (s *Server) clearGoTreePerson(w http.ResponseWriter, r *http.Request) {
	me, err := s.Bridge.SetMe(r.Context(), userFrom(r).ID, 0)
	s.respond(w, http.StatusOK, me, err)
}

func (s *Server) searchGoTree(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), goTreeLookup)
	defer cancel()
	list, err := s.Bridge.SearchPersons(ctx, r.URL.Query().Get("q"))
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) goTreePreview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), goTreeLookup)
	defer cancel()
	p, err := s.Bridge.Preview(ctx, id, userFrom(r).ID)
	s.respond(w, http.StatusOK, p, err)
}

func (s *Server) sendToGoTree(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in bridge.SendInput
	if !decode(w, r, &in) {
		return
	}
	// The send goes on when the browser leaves: stopping halfway would only
	// leave the recording for the next send.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), goTreeSend)
	defer cancel()
	user := userFrom(r)
	res, err := s.Bridge.Send(ctx, id, user.ID, in)
	if err == nil {
		s.Log.Info("entry sent to GoTree", "by", user.Username, "entry", id, "story", res.StoryID, "audio", res.Audio)
	}
	s.respond(w, http.StatusOK, res, err)
}

// ownGoTreeOnly drops the GoTree state of entries the user does not own:
// whether and when someone sent an entry is theirs to know.
func ownGoTreeOnly(list []store.Entry, userID int64) {
	for i := range list {
		if list[i].UserID != userID {
			list[i].GoTree = nil
		}
	}
}
