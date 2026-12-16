// Package bridge hands confirmed family entries over to GoTree: it finds
// the people of an entry in the tree, sends the story and its recording,
// and keeps what was sent (docs/gotree-bridge.md).
package bridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/praetorianer777/tagebuch/internal/gotree"
	"github.com/praetorianer777/tagebuch/internal/services"
	"github.com/praetorianer777/tagebuch/internal/store"
)

// SourceSetting names the setting that holds this installation's part of
// the external ids. It is generated once and never shown or changed: a new
// one would make GoTree take every entry sent again for a new story.
const SourceSetting = "gotreeSource"

const (
	searchLimit = 20
	treeUp      = 4
	treeDown    = 2
	// birthLookup is short: it runs while a page waits.
	birthLookup = 3 * time.Second
)

// Bridge does the hand-over for the API.
type Bridge struct {
	Store *store.Store
	// Settings returns the settings in effect (services.Manager.Current).
	Settings func(context.Context) (map[string]string, error)
	// AudioPath turns an entry's audio path into a file path.
	AudioPath func(rel string) string
	HTTP      *http.Client
	// Location is the time zone entry dates are taken in; nil means UTC.
	Location *time.Location
}

var (
	errOff      = store.NewError(store.ErrConflict, "gotree_off", "GoTree is not set up", nil)
	errNoPerson = store.NewError(store.ErrConflict, "gotree_no_person",
		"choose who you are in GoTree first (account settings)", nil)
	errPersonGone = store.NewError(store.ErrConflict, "gotree_person_gone",
		"the person you chose as yourself is no longer in GoTree; choose again in the account settings", nil)
	errNotEligible = store.NewError(store.ErrConflict, "gotree_not_eligible",
		"only confirmed family entries go to GoTree", nil)
	errChangedThere = store.NewError(store.ErrConflict, "gotree_changed_there",
		"the story was changed in GoTree since it was sent; confirm to overwrite it", nil)
	errUnknownPerson = store.NewError(store.ErrInvalid, "gotree_unknown_person", "there is no such person in GoTree",
		nil)
)

// upstream turns a failed GoTree call into an error the app can show.
func upstream(err error) error {
	var coded *store.Error
	if err == nil || errors.As(err, &coded) {
		return err
	}
	detail := err.Error()
	var se *gotree.StatusError
	if errors.As(err, &se) {
		detail = se.Message
	}
	params := map[string]any{"detail": detail}
	switch {
	case errors.Is(err, gotree.ErrUnreachable):
		return store.NewError(store.ErrUpstream, "gotree_unreachable", "GoTree cannot be reached: "+detail, params)
	case errors.Is(err, gotree.ErrUnauthorized):
		return store.NewError(store.ErrUpstream, "gotree_bad_token", "GoTree does not accept the token", nil)
	case errors.Is(err, gotree.ErrForbidden) && se != nil && len(se.MissingScopes) > 0:
		return missingScopes(se.MissingScopes)
	case errors.Is(err, gotree.ErrForbidden):
		return store.NewError(store.ErrUpstream, "gotree_read_only",
			"the GoTree token may only read; it needs the role edit", nil)
	case errors.Is(err, gotree.ErrRejected):
		return store.NewError(store.ErrUpstream, "gotree_rejected", "GoTree rejected the story: "+detail, params)
	}
	if se != nil {
		params["status"] = se.Status
	}
	return store.NewError(store.ErrUpstream, "gotree_failed", "GoTree failed: "+detail, params)
}

func missingScopes(scopes []string) error {
	list := strings.Join(scopes, ", ")
	return store.NewError(store.ErrUpstream, "gotree_missing_scopes", "the GoTree token lacks "+list,
		map[string]any{"scopes": list})
}

// conn returns a client for the GoTree currently set, or errOff.
func (b *Bridge) conn(ctx context.Context) (*gotree.HTTP, error) {
	c, err := b.Settings(ctx)
	if err != nil {
		return nil, err
	}
	u, token := strings.TrimSpace(c[services.GoTreeURL]), strings.TrimSpace(c[services.GoTreeToken])
	if u == "" || token == "" {
		return nil, errOff
	}
	return &gotree.HTTP{BaseURL: u, Token: token, Client: b.HTTP}, nil
}

func (b *Bridge) source(ctx context.Context) (string, error) {
	r := make([]byte, 6)
	if _, err := rand.Read(r); err != nil {
		return "", err
	}
	return b.Store.EnsureSetting(ctx, SourceSetting, hex.EncodeToString(r))
}

// Test checks address and token without changing anything in GoTree.
func (b *Bridge) Test(ctx context.Context) services.TestResult {
	start := time.Now()
	res := b.test(ctx)
	res.Seconds = time.Since(start).Seconds()
	return res
}

func (b *Bridge) test(ctx context.Context) services.TestResult {
	fail := func(err error) services.TestResult {
		res := services.TestResult{Detail: err.Error()}
		var coded *store.Error
		if errors.As(upstream(err), &coded) {
			res.Detail, res.Code, res.Params = coded.Message, coded.Code, coded.Params
		}
		return res
	}
	c, err := b.conn(ctx)
	if err != nil {
		return fail(err)
	}
	health, err := c.Health(ctx)
	if err != nil {
		if !errors.Is(err, gotree.ErrUnreachable) {
			err = fmt.Errorf("%w: %v", gotree.ErrUnreachable, err)
		}
		return fail(err)
	}
	ok, err := c.SupportsExternalIDs(ctx)
	if err != nil {
		return fail(err)
	}
	if !ok {
		return fail(store.NewError(store.ErrUpstream, "gotree_too_old",
			"this GoTree cannot take stories by external id yet; it needs a version after 0.1.0",
			map[string]any{"version": health.Version}))
	}
	persons, err := c.CountPersons(ctx)
	if err != nil {
		return fail(err)
	}
	missing, err := c.MissingScopes(ctx)
	if err != nil {
		return fail(err)
	}
	if len(missing) > 0 {
		return fail(missingScopes(missing))
	}
	return services.TestResult{OK: true, Code: "gotree_ok",
		Detail: fmt.Sprintf("GoTree %s, %d people, token may edit", health.Version, persons),
		Params: map[string]any{"version": health.Version, "persons": persons}}
}

// Person is a GoTree person as the app shows them.
type Person struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Sex       string `json:"sex"`
	BirthDate string `json:"birthDate"`
	DeathDate string `json:"deathDate"`
}

func person(p gotree.PersonRef) Person {
	name := strings.Join(strings.Fields(p.GivenNames+" "+p.Surname), " ")
	if name == "" {
		name = fmt.Sprintf("#%d", p.ID)
	}
	return Person{ID: p.ID, Name: name, Sex: p.Sex, BirthDate: p.BirthDate, DeathDate: p.DeathDate}
}

// Me is the hand-over state of one account.
type Me struct {
	// Configured is set when an admin set up GoTree.
	Configured bool `json:"configured"`
	// Person is who the account owner is in GoTree, nil if not chosen.
	Person *store.GoTreePerson `json:"person"`
}

// Me tells an account whether GoTree is set up and who it is there.
func (b *Bridge) Me(ctx context.Context, userID int64) (Me, error) {
	var me Me
	c, err := b.conn(ctx)
	if err != nil && !errors.Is(err, errOff) {
		return me, err
	}
	me.Configured = err == nil
	p, err := b.Store.GoTreePerson(ctx, userID)
	if err != nil {
		return me, err
	}
	if p.ID == 0 {
		return me, nil
	}
	// Accounts linked before the birth year was kept, or whose person got
	// a birth date in GoTree since, learn it here. GoTree being away only
	// leaves the year unknown.
	if p.BirthYear == 0 && me.Configured {
		lookup, cancel := context.WithTimeout(ctx, birthLookup)
		found, err := c.Person(lookup, p.ID)
		cancel()
		if err == nil && gotree.Year(found.BirthDate) != 0 {
			p.BirthYear = gotree.Year(found.BirthDate)
			if err := b.Store.SetGoTreePerson(ctx, userID, p); err != nil {
				return me, err
			}
		}
	}
	me.Person = &p
	return me, nil
}

// SearchPersons searches GoTree's people by name, for an account to find
// itself.
func (b *Bridge) SearchPersons(ctx context.Context, q string) ([]Person, error) {
	c, err := b.conn(ctx)
	if err != nil {
		return nil, err
	}
	list := []Person{}
	q = strings.TrimSpace(q)
	if q == "" {
		return list, nil
	}
	hits, err := c.SearchPersons(ctx, q, searchLimit)
	if err != nil {
		return nil, upstream(err)
	}
	for _, h := range hits {
		list = append(list, person(h))
	}
	return list, nil
}

// SetMe links an account to a GoTree person; 0 removes the link.
func (b *Bridge) SetMe(ctx context.Context, userID, personID int64) (Me, error) {
	p := store.GoTreePerson{}
	if personID != 0 {
		c, err := b.conn(ctx)
		if err != nil {
			return Me{}, err
		}
		found, err := c.Person(ctx, personID)
		if errors.Is(err, gotree.ErrNotFound) {
			return Me{}, errUnknownPerson
		}
		if err != nil {
			return Me{}, upstream(err)
		}
		p = store.GoTreePerson{ID: found.ID, Name: person(found).Name, BirthYear: gotree.Year(found.BirthDate)}
	}
	if err := b.Store.SetGoTreePerson(ctx, userID, p); err != nil {
		return Me{}, err
	}
	return b.Me(ctx, userID)
}

// job is what preview and send share: the entry, who sends it and what
// GoTree and Tagebuch know about its story.
type job struct {
	c      gotree.Client
	entry  store.Entry
	owner  gotree.PersonRef
	source string
	extID  string
	state  *store.GoTreeState
	remote *gotree.StoryRef
}

func (b *Bridge) start(ctx context.Context, entryID, userID int64) (*job, error) {
	e, err := b.Store.Entry(ctx, entryID)
	if err != nil {
		return nil, err
	}
	// Only the author may send an entry; for anyone else it does not exist.
	if e.UserID != userID {
		return nil, store.ErrNotFound
	}
	if !gotree.Eligible(e) {
		return nil, errNotEligible
	}
	c, err := b.conn(ctx)
	if err != nil {
		return nil, err
	}
	me, err := b.Store.GoTreePerson(ctx, userID)
	if err != nil {
		return nil, err
	}
	if me.ID == 0 {
		return nil, errNoPerson
	}
	j := &job{c: c, entry: e}
	j.owner, err = c.Person(ctx, me.ID)
	if errors.Is(err, gotree.ErrNotFound) {
		return nil, errPersonGone
	}
	if err != nil {
		return nil, upstream(err)
	}
	if j.source, err = b.source(ctx); err != nil {
		return nil, err
	}
	j.extID = gotree.ExternalID(j.source, e.ID)
	if st, err := b.Store.GoTreeState(ctx, e.ID); err == nil {
		j.state = &st
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	remote, err := c.Story(ctx, j.extID)
	switch {
	case err == nil:
		j.remote = &remote
	case !errors.Is(err, gotree.ErrNotFound):
		return nil, upstream(err)
	}
	return j, nil
}

// changedThere reports whether the story was edited in GoTree since
// Tagebuch sent it.
// An empty stored updatedAt means Tagebuch could not read it back after its
// own last write, so a difference proves nothing.
func (j *job) changedThere() bool {
	return j.state != nil && j.state.RemoteUpdatedAt != "" && j.remote != nil &&
		j.remote.UpdatedAt != j.state.RemoteUpdatedAt
}

// Mention is one person of an entry with the GoTree people it may be.
type Mention struct {
	Name     string `json:"name"`
	Relation string `json:"relation"`
	// Candidates fit the relation; Others were found by name but do not.
	Candidates []Person `json:"candidates"`
	Others     []Person `json:"others"`
	// Selected is the person proposed, 0 for none; Source says why: "sent"
	// (the author's pick for this mention when the entry was last sent,
	// also when it was left out), "remembered" (picked for this mention in
	// another entry) or "match" (the only candidate).
	Selected int64  `json:"selected"`
	Source   string `json:"source"`
}

// Sent describes an earlier hand-over of the entry.
type Sent struct {
	StoryID int64  `json:"storyId"`
	SentAt  string `json:"sentAt"`
	Audio   string `json:"audio"`
	// ChangedHere: the entry was edited since; ChangedThere: the story
	// was edited in GoTree since, so sending again overwrites that;
	// GoneThere: the story was deleted in GoTree, sending makes it again.
	ChangedHere  bool `json:"changedHere"`
	ChangedThere bool `json:"changedThere"`
	GoneThere    bool `json:"goneThere"`
}

// Preview is what sending an entry would do.
type Preview struct {
	Title    string    `json:"title"`
	Date     string    `json:"date"`
	Kind     string    `json:"kind"`
	Mood     string    `json:"mood"`
	Privacy  string    `json:"privacy"`
	Author   Person    `json:"author"`
	Mentions []Mention `json:"mentions"`
	Sent     *Sent     `json:"sent"`
}

// Preview finds the entry's people in GoTree and says what a send would do.
func (b *Bridge) Preview(ctx context.Context, entryID, userID int64) (Preview, error) {
	j, err := b.start(ctx, entryID, userID)
	if err != nil {
		return Preview{}, err
	}
	story, err := gotree.FromEntry(j.entry, gotree.Mapping{Source: j.source, Location: b.Location, AuthorID: j.owner.ID})
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Title: story.Title, Date: story.Date, Kind: story.Kind, Mood: story.Mood, Privacy: story.Privacy,
		Author: person(j.owner), Mentions: []Mention{}}
	if j.state != nil {
		p.Sent = &Sent{StoryID: j.state.StoryID, SentAt: j.state.SentAt, Audio: j.state.Audio,
			ChangedHere: j.state.EntryUpdatedAt != j.entry.UpdatedAt, ChangedThere: j.changedThere(),
			GoneThere: j.remote == nil}
	}
	choices, err := b.Store.GoTreeChoices(ctx, userID)
	if err != nil {
		return Preview{}, err
	}
	m := matcher{c: j.c, owner: j.owner.ID, rels: map[int64]gotree.Relationship{}, known: map[int64]gotree.PersonRef{}}
	for _, mention := range gotree.Mentions(j.entry) {
		fit, others, err := m.find(ctx, mention)
		if err != nil {
			return Preview{}, upstream(err)
		}
		mp := Mention{Name: mention.Name, Relation: mention.Relation, Candidates: list(fit), Others: list(others)}
		key := gotree.ChoiceKey(mention)
		if id, ok := lastPick(j.state, key); ok {
			if id == 0 {
				mp.Source = "sent"
			} else if pr, err := m.person(ctx, id); err == nil {
				mp.Selected, mp.Source = id, "sent"
				if !slices.ContainsFunc(slices.Concat(fit, others), func(x gotree.PersonRef) bool { return x.ID == id }) {
					mp.Others = append(mp.Others, person(pr))
				}
			} else if !errors.Is(err, gotree.ErrNotFound) {
				return Preview{}, upstream(err)
			}
		}
		if id := choices[key]; mp.Source == "" && id != 0 {
			if pr, err := m.person(ctx, id); err == nil {
				mp.Selected, mp.Source = id, "remembered"
				if !slices.ContainsFunc(slices.Concat(fit, others), func(x gotree.PersonRef) bool { return x.ID == id }) {
					mp.Others = append(mp.Others, person(pr))
				}
			} else if !errors.Is(err, gotree.ErrNotFound) {
				return Preview{}, upstream(err)
			}
		}
		if mp.Source == "" && len(fit) == 1 {
			mp.Selected, mp.Source = fit[0].ID, "match"
		}
		p.Mentions = append(p.Mentions, mp)
	}
	return p, nil
}

// lastPick returns the author's pick for a mention key at the last send of
// the entry, if it was sent.
func lastPick(st *store.GoTreeState, key string) (int64, bool) {
	if st == nil || st.Picks == nil {
		return 0, false
	}
	id, ok := st.Picks[key]
	return id, ok
}

func list(refs []gotree.PersonRef) []Person {
	out := make([]Person, 0, len(refs))
	for _, r := range refs {
		out = append(out, person(r))
	}
	return out
}

// matcher looks up mentions for one preview, asking GoTree for each
// relationship and the owner's relatives at most once.
type matcher struct {
	c         gotree.Client
	owner     int64
	rels      map[int64]gotree.Relationship
	known     map[int64]gotree.PersonRef
	relatives []gotree.PersonRef
	haveTree  bool
}

func (m *matcher) person(ctx context.Context, id int64) (gotree.PersonRef, error) {
	if p, ok := m.known[id]; ok {
		return p, nil
	}
	p, err := m.c.Person(ctx, id)
	if err == nil {
		m.known[id] = p
	}
	return p, err
}

// find returns the people a mention may be: those that fit its relation,
// and, for a mention with a name, those found by name that do not.
func (m *matcher) find(ctx context.Context, mention gotree.Mention) (fit, others []gotree.PersonRef, err error) {
	var hits []gotree.PersonRef
	if mention.Name != "" {
		hits, err = m.c.SearchPersons(ctx, mention.Name, searchLimit)
	} else {
		if !m.haveTree {
			m.relatives, err = m.c.Relatives(ctx, m.owner, treeUp, treeDown)
			m.haveTree = err == nil
		}
		hits = m.relatives
	}
	if err != nil {
		return nil, nil, err
	}
	for _, h := range hits {
		if h.ID == m.owner {
			continue
		}
		m.known[h.ID] = h
		ok := true
		if gotree.Shaped(mention.Relation) {
			ok = gotree.MayBe(mention.Relation, h.Sex)
			if ok {
				rel, cached := m.rels[h.ID]
				if !cached {
					if rel, err = m.c.Relationship(ctx, m.owner, h.ID); err != nil {
						return nil, nil, err
					}
					m.rels[h.ID] = rel
				}
				ok = gotree.Fits(mention.Relation, h.Sex, rel)
			}
		}
		switch {
		case ok:
			fit = append(fit, h)
		case mention.Name != "":
			others = append(others, h)
		}
	}
	slices.SortFunc(fit, byName)
	slices.SortFunc(others, byName)
	return fit, others, nil
}

func byName(a, b gotree.PersonRef) int {
	return strings.Compare(person(a).Name, person(b).Name)
}

// Pick is the author's choice for one mention: a GoTree person, or 0 to
// leave the mention out.
type Pick struct {
	Name     string `json:"name"`
	Relation string `json:"relation"`
	PersonID int64  `json:"personId"`
}

// SendInput is what the author confirmed in the preview.
type SendInput struct {
	Persons []Pick `json:"persons"`
	// Overwrite confirms replacing a story that was edited in GoTree.
	Overwrite bool `json:"overwrite"`
}

// Result is the outcome of a send.
type Result struct {
	Entry   store.Entry `json:"entry"`
	StoryID int64       `json:"storyId"`
	// Audio is store.AudioSent, AudioTooLarge or AudioMissing.
	Audio string `json:"audio"`
}

// Send creates or replaces the entry's story in GoTree and uploads its
// recording. Once GoTree has the story, Tagebuch keeps its id before going
// on with the recording, so that a failure there leaves nothing that a
// second send does not complete.
func (b *Bridge) Send(ctx context.Context, entryID, userID int64, in SendInput) (Result, error) {
	j, err := b.start(ctx, entryID, userID)
	if err != nil {
		return Result{}, err
	}
	if j.changedThere() && !in.Overwrite {
		return Result{}, errChangedThere
	}
	picks := map[gotree.Mention]int64{}
	choices := map[string]int64{}
	mentions := gotree.Mentions(j.entry)
	// Mentions the author did not send a pick for were left out, which the
	// next preview has to keep.
	sentPicks := map[string]int64{}
	for _, m := range mentions {
		sentPicks[gotree.ChoiceKey(m)] = 0
	}
	for _, p := range in.Persons {
		mention := gotree.Mention{Name: strings.Join(strings.Fields(p.Name), " "), Relation: p.Relation}
		if p.PersonID < 0 || !slices.Contains(mentions, mention) {
			continue
		}
		picks[mention] = p.PersonID
		choices[gotree.ChoiceKey(mention)] = p.PersonID
		sentPicks[gotree.ChoiceKey(mention)] = p.PersonID
	}
	story, err := gotree.FromEntry(j.entry, gotree.Mapping{Source: j.source, Location: b.Location, AuthorID: j.owner.ID,
		Persons: picks})
	if err != nil {
		return Result{}, err
	}
	sent := make([]int64, 0, len(story.Links))
	for _, l := range story.Links {
		sent = append(sent, l.EntityID)
	}
	story.Links = mergeLinks(story.Links, j.remote, j.state)

	ref, err := j.c.PutStory(ctx, story)
	if err != nil {
		return Result{}, upstream(err)
	}
	// The recording may still change the story's updatedAt, so the one to
	// compare with later is read back once Tagebuch is done writing; until
	// then it stays unverified.
	st := store.GoTreeState{EntryID: j.entry.ID, StoryID: ref.ID, Audio: store.AudioPending,
		SentAt: time.Now().UTC().Format(time.RFC3339), EntryUpdatedAt: j.entry.UpdatedAt, PersonIDs: sent,
		Picks: sentPicks}
	var before store.GoTreeState
	if j.state != nil {
		before = *j.state
		st.MediaID = before.MediaID
	}
	if err := b.Store.SaveGoTreeState(ctx, st); err != nil {
		return Result{}, err
	}
	if err := b.Store.SaveGoTreeChoices(ctx, userID, choices); err != nil {
		return Result{}, err
	}

	audio, mediaID, recErr := b.sendRecording(ctx, j, story, ref.ID, before)
	if mediaID != 0 {
		st.MediaID = mediaID
	}
	if recErr == nil {
		st.Audio = audio
	}
	if after, err := j.c.Story(ctx, j.extID); err == nil {
		st.RemoteUpdatedAt = after.UpdatedAt
	}
	if err := b.Store.SaveGoTreeState(ctx, st); err != nil {
		return Result{}, err
	}
	if recErr != nil {
		return Result{}, upstream(recErr)
	}
	e, err := b.Store.Entry(ctx, j.entry.ID)
	return Result{Entry: e, StoryID: st.StoryID, Audio: st.Audio}, err
}

// mergeLinks gives the story the persons picked now and keeps every link
// that was made in GoTree: those that Tagebuch did not send last time.
func mergeLinks(picked []gotree.Link, remote *gotree.StoryRef, state *store.GoTreeState) []gotree.Link {
	out := append([]gotree.Link{}, picked...)
	if remote == nil {
		return out
	}
	for _, l := range remote.Links {
		ours := state != nil && l.EntityType == "person" && slices.Contains(state.PersonIDs, l.EntityID)
		link := gotree.Link{EntityType: l.EntityType, EntityID: l.EntityID}
		if !ours && !slices.Contains(out, link) {
			out = append(out, link)
		}
	}
	return out
}

// sendRecording uploads the entry's recording and sets its metadata. It
// returns the medium once GoTree has it, also when setting the metadata
// failed. When there is nothing to upload now (file gone, over GoTree's
// limit) but an earlier send got the recording over, that one is still
// linked to the story: it counts as sent and gets the current metadata.
func (b *Bridge) sendRecording(ctx context.Context, j *job, story gotree.Story, storyID int64,
	before store.GoTreeState) (audio string, mediaID int64, err error) {
	meta := gotree.RecordingFromEntry(j.entry, story, b.Location)
	kept := func(audio string) (string, int64, error) {
		if before.MediaID == 0 {
			return audio, 0, nil
		}
		if err := j.c.UpdateRecording(ctx, before.MediaID, meta); err != nil {
			return "", before.MediaID, err
		}
		return store.AudioSent, before.MediaID, nil
	}
	f, err := os.Open(b.AudioPath(j.entry.AudioPath))
	if errors.Is(err, fs.ErrNotExist) {
		return kept(store.AudioMissing)
	}
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	id, err := j.c.UploadRecording(ctx, storyID, gotree.UploadName(j.entry.AudioPath, j.entry.AudioMime), f)
	if errors.Is(err, gotree.ErrTooLarge) {
		return kept(store.AudioTooLarge)
	}
	if err != nil {
		return "", 0, err
	}
	if err := j.c.UpdateRecording(ctx, id, meta); err != nil {
		return "", id, err
	}
	return store.AudioSent, id, nil
}
