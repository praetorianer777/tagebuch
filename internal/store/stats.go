package store

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
)

// ChangeCount is how often a suggested value was changed to another one.
type ChangeCount struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Count int    `json:"count"`
}

// FieldStats counts, for one field, the confirmed entries that carry a
// suggestion (Total) and those where the confirmed value differs
// (Changed). Changes lists the most common changes of single values.
type FieldStats struct {
	Total   int           `json:"total"`
	Changed int           `json:"changed"`
	Changes []ChangeCount `json:"changes"`
}

// PeriodStats splits changed periods into ones replaced by another date,
// cleared and added where the model proposed none.
type PeriodStats struct {
	FieldStats
	Modified int `json:"modified"`
	Cleared  int `json:"cleared"`
	Added    int `json:"added"`
}

// PlaceStats counts entries that lost or gained places, and how many
// places were removed and added in all. Place names are never reported.
type PlaceStats struct {
	FieldStats
	EntriesRemoved int `json:"entriesRemoved"`
	EntriesAdded   int `json:"entriesAdded"`
	Removed        int `json:"removed"`
	Added          int `json:"added"`
}

// TopicCount is how often a topic was removed or added.
type TopicCount struct {
	Topic string `json:"topic"`
	Count int    `json:"count"`
}

// TopicStats lists the topics removed and added most often.
type TopicStats struct {
	FieldStats
	Removed []TopicCount `json:"removed"`
	Added   []TopicCount `json:"added"`
}

// PersonStats counts entries where persons were added, removed, given
// another relation or another name; Changes lists relation changes such as
// unknown → daughter. Persons are matched by their mention.
type PersonStats struct {
	FieldStats
	EntriesAdded    int `json:"entriesAdded"`
	EntriesRemoved  int `json:"entriesRemoved"`
	RelationChanged int `json:"relationChanged"`
	NameChanged     int `json:"nameChanged"`
}

// CorrectionStats is how often the users corrected the model, over the
// confirmed entries of all accounts. It holds counts and fixed category
// values only, never text, names or places of an entry.
type CorrectionStats struct {
	Since   string      `json:"since"`
	Mood    FieldStats  `json:"mood"`
	Family  FieldStats  `json:"family"`
	Kind    FieldStats  `json:"kind"`
	Period  PeriodStats `json:"period"`
	Places  PlaceStats  `json:"places"`
	Topics  TopicStats  `json:"topics"`
	Persons PersonStats `json:"persons"`
}

// topChanges is how many of the most common changes a field reports.
const topChanges = 5

type tally map[[2]string]int

func (t tally) add(from, to string) { t[[2]string{from, to}]++ }

func (t tally) top() []ChangeCount {
	list := make([]ChangeCount, 0, len(t))
	for k, n := range t {
		list = append(list, ChangeCount{From: k[0], To: k[1], Count: n})
	}
	slices.SortFunc(list, func(a, b ChangeCount) int {
		return cmp.Or(b.Count-a.Count, strings.Compare(a.From, b.From), strings.Compare(a.To, b.To))
	})
	return list[:min(len(list), topChanges)]
}

func topTopics(m map[string]int) []TopicCount {
	list := make([]TopicCount, 0, len(m))
	for topic, n := range m {
		list = append(list, TopicCount{Topic: topic, Count: n})
	}
	slices.SortFunc(list, func(a, b TopicCount) int {
		return cmp.Or(b.Count-a.Count, strings.Compare(a.Topic, b.Topic))
	})
	return list[:min(len(list), topChanges)]
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// missing returns the items of a that b lacks, comparing with key.
func missing(a, b []string, key func(string) string) []string {
	have := map[string]bool{}
	for _, x := range b {
		have[key(x)] = true
	}
	var out []string
	for _, x := range a {
		if !have[key(x)] {
			out = append(out, x)
		}
	}
	return out
}

func samePerson(a, b string) bool { return MemoryKey(a) == MemoryKey(b) }

// CorrectionStats compares the model's suggestions with the confirmed
// values of all accounts' confirmed entries, those confirmed on or after
// since if it is not zero. Each field only counts entries classified after
// the model was first asked for it.
func (s *Store) CorrectionStats(ctx context.Context, since time.Time) (CorrectionStats, error) {
	out := CorrectionStats{}
	query := `SELECT ` + entryCols + entryFrom + ` WHERE e.status = ?`
	args := []any{StatusConfirmed}
	if !since.IsZero() {
		out.Since = since.Format(time.DateOnly)
		query += ` AND e.confirmed_at >= ?`
		args = append(args, since.UTC().Format(time.RFC3339))
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return out, err
	}
	var list []Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		list = append(list, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	cond, condArgs := `entry_id IN (SELECT id FROM entries WHERE status = ?)`, []any{StatusConfirmed}
	if err := s.fillDetails(ctx, list, cond, condArgs...); err != nil {
		return out, err
	}

	mood, family, kind, relations := tally{}, tally{}, tally{}, tally{}
	topicsRemoved, topicsAdded := map[string]int{}, map[string]int{}
	for _, e := range list {
		if e.SuggestedMood != "" {
			out.Mood.Total++
			if e.Mood != e.SuggestedMood {
				out.Mood.Changed++
				mood.add(e.SuggestedMood, e.Mood)
			}
		}
		if e.SuggestedFamily != nil {
			out.Family.Total++
			if e.Family != *e.SuggestedFamily {
				out.Family.Changed++
				family.add(yesNo(*e.SuggestedFamily), yesNo(e.Family))
			}
		}
		// Kind and period were first asked for together, so an empty
		// suggested kind also means no period was suggested.
		if e.SuggestedKind != "" {
			out.Kind.Total++
			if e.Kind != e.SuggestedKind {
				out.Kind.Changed++
				kind.add(e.SuggestedKind, e.Kind)
			}
			out.Period.Total++
			switch {
			case e.Period == e.SuggestedPeriod:
			case e.Period == "":
				out.Period.Cleared++
			case e.SuggestedPeriod == "":
				out.Period.Added++
			default:
				out.Period.Modified++
			}
			if e.Period != e.SuggestedPeriod {
				out.Period.Changed++
			}
		}
		if e.SuggestedPlaces != nil {
			out.Places.Total++
			removed := missing(e.SuggestedPlaces, e.Places, MemoryKey)
			added := missing(e.Places, e.SuggestedPlaces, MemoryKey)
			out.Places.Removed += len(removed)
			out.Places.Added += len(added)
			if len(removed) > 0 {
				out.Places.EntriesRemoved++
			}
			if len(added) > 0 {
				out.Places.EntriesAdded++
			}
			if len(removed)+len(added) > 0 {
				out.Places.Changed++
			}
		}
		if e.SuggestedTopics != nil {
			out.Topics.Total++
			same := func(t string) string { return t }
			removed := missing(e.SuggestedTopics, e.Topics, same)
			added := missing(e.Topics, e.SuggestedTopics, same)
			for _, t := range removed {
				topicsRemoved[t]++
			}
			for _, t := range added {
				topicsAdded[t]++
			}
			if len(removed)+len(added) > 0 {
				out.Topics.Changed++
			}
		}
		if e.SuggestedPersons != nil {
			out.Persons.Total++
			if countPersons(&out.Persons, relations, e.SuggestedPersons, e.Persons) {
				out.Persons.Changed++
			}
		}
	}
	out.Mood.Changes = mood.top()
	out.Family.Changes = family.top()
	out.Kind.Changes = kind.top()
	out.Period.Changes = []ChangeCount{}
	out.Places.Changes = []ChangeCount{}
	out.Topics.Changes = []ChangeCount{}
	out.Topics.Removed = topTopics(topicsRemoved)
	out.Topics.Added = topTopics(topicsAdded)
	out.Persons.Changes = relations.top()
	return out, nil
}

// countPersons adds one entry's person corrections to st and reports
// whether there were any.
func countPersons(st *PersonStats, relations tally, suggested, confirmed []Person) bool {
	mentions := func(list []Person) []string {
		out := make([]string, len(list))
		for i, p := range list {
			out[i] = p.Mention
		}
		return out
	}
	removed := missing(mentions(suggested), mentions(confirmed), MemoryKey)
	added := missing(mentions(confirmed), mentions(suggested), MemoryKey)
	if len(removed) > 0 {
		st.EntriesRemoved++
	}
	if len(added) > 0 {
		st.EntriesAdded++
	}
	changed := len(removed)+len(added) > 0
	relationChanged, nameChanged := false, false
	for _, sp := range suggested {
		i := slices.IndexFunc(confirmed, func(cp Person) bool { return samePerson(cp.Mention, sp.Mention) })
		if i < 0 {
			continue
		}
		cp := confirmed[i]
		if cp.Relation != sp.Relation {
			relationChanged = true
			relations.add(sp.Relation, cp.Relation)
		}
		if !samePerson(cp.Name, sp.Name) {
			nameChanged = true
		}
	}
	if relationChanged {
		st.RelationChanged++
	}
	if nameChanged {
		st.NameChanged++
	}
	return changed || relationChanged || nameChanged
}
