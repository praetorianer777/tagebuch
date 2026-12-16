package store

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Kinds of pattern hints, in the order they are offered.
const (
	PatternDecadeGap   = "decade_gap"
	PatternPersonMood  = "person_mood"
	PatternTopicMood   = "topic_mood"
	PatternMoodChange  = "mood_change"
	PatternAbsent      = "absent"
	PatternWeekdayMood = "weekday_mood"
	PatternTimeOfDay   = "time_of_day"
)

var patternKinds = []string{PatternDecadeGap, PatternPersonMood, PatternTopicMood, PatternMoodChange, PatternAbsent,
	PatternWeekdayMood, PatternTimeOfDay}

// MaxPatterns is how many hints are shown at a time, at most one per kind.
const MaxPatterns = 3

// Thresholds below which a pattern is too thin to mention: with few
// entries any split looks like a pattern.
const (
	minGroup       = 6    // entries with a person, topic or weekday
	minShare       = 0.6  // share of one mood in the group
	minLift        = 0.25 // above the share in all entries
	minRecent      = 8    // entries in the last 30 days for a change
	minBefore      = 15   // entries in the 90 days before
	minChange      = 0.2  // difference of the shares
	minTimed       = 10   // entries for a time of day
	minMemories    = 3    // memories with a year for decade gaps
	minAbsentCount = 5    // diary entries naming the person
	minAbsentWeeks = 3    // different weeks they were named in
	absentAfter    = 6 * 7 * 24 * time.Hour
	absentUntil    = 365 * 24 * time.Hour
)

// Pattern is a hint about the user's own confirmed entries. Params hold
// the values its text needs; the app words it.
type Pattern struct {
	// Key identifies the hint for dismissing it; it changes when the
	// underlying fact does, so a new fact is shown again.
	Key    string         `json:"key"`
	Kind   string         `json:"kind"`
	Params map[string]any `json:"params"`
	score  float64
}

// Patterns are the hints to show and how many were dismissed.
type Patterns struct {
	Patterns  []Pattern `json:"patterns"`
	Dismissed int       `json:"dismissed"`
}

type patternEntry struct {
	id       int64
	recorded time.Time
	spoken   time.Time
	mood     string
	kind     string
	period   string
}

// Patterns finds hints in the user's confirmed entries. offset is the
// user's offset from UTC, for weekdays and times of day.
func (s *Store) Patterns(ctx context.Context, userID int64, offset time.Duration) (Patterns, error) {
	entries, err := s.patternEntries(ctx, userID)
	if err != nil {
		return Patterns{}, err
	}
	persons, names, err := s.patternLabels(ctx, userID, `SELECT p.entry_id, p.name FROM entry_persons p
		JOIN entries e ON e.id = p.entry_id WHERE e.user_id = ? AND e.status = ? AND p.name <> ''`)
	if err != nil {
		return Patterns{}, err
	}
	topics, _, err := s.patternLabels(ctx, userID, `SELECT t.entry_id, t.topic FROM entry_topics t
		JOIN entries e ON e.id = t.entry_id WHERE e.user_id = ? AND e.status = ?`)
	if err != nil {
		return Patterns{}, err
	}
	dismissed, err := s.dismissedPatterns(ctx, userID)
	if err != nil {
		return Patterns{}, err
	}
	now := s.now()
	byID := map[int64]patternEntry{}
	for _, e := range entries {
		byID[e.id] = e
	}
	overall := moodShares(entries)
	candidates := map[string][]Pattern{
		PatternDecadeGap:   decadeGaps(entries, now),
		PatternPersonMood:  groupMoods(PatternPersonMood, "name", persons, names, byID, overall),
		PatternTopicMood:   groupMoods(PatternTopicMood, "topic", topics, nil, byID, overall),
		PatternMoodChange:  moodChange(entries, now),
		PatternAbsent:      absent(persons, names, byID, now),
		PatternWeekdayMood: weekdayMoods(entries, offset, overall),
		PatternTimeOfDay:   timesOfDay(entries, offset),
	}
	out := Patterns{Patterns: []Pattern{}, Dismissed: len(dismissed)}
	for _, kind := range patternKinds {
		if len(out.Patterns) == MaxPatterns {
			break
		}
		if dismissed["kind:"+kind] {
			continue
		}
		list := candidates[kind]
		slices.SortStableFunc(list, func(a, b Pattern) int { return cmp.Compare(b.score, a.score) })
		for _, p := range list {
			if !dismissed[p.Key] {
				out.Patterns = append(out.Patterns, p)
				break
			}
		}
	}
	return out, nil
}

func (s *Store) patternEntries(ctx context.Context, userID int64) ([]patternEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, recorded_at, spoken_at, mood, kind, period FROM entries
		WHERE user_id = ? AND status = ? ORDER BY recorded_at, id`, userID, StatusConfirmed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []patternEntry
	for rows.Next() {
		var e patternEntry
		var recorded, spoken string
		if err := rows.Scan(&e.id, &recorded, &spoken, &e.mood, &e.kind, &e.period); err != nil {
			return nil, err
		}
		e.recorded, _ = time.Parse(time.RFC3339, recorded)
		e.spoken, _ = time.Parse(time.RFC3339, spoken)
		if e.spoken.IsZero() {
			e.spoken = e.recorded
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// patternLabels maps each lower-cased label to the entries carrying it,
// and to its latest spelling.
func (s *Store) patternLabels(ctx context.Context, userID int64, query string) (map[string][]int64, map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY e.recorded_at, e.id`, userID, StatusConfirmed)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ids := map[string][]int64{}
	names := map[string]string{}
	for rows.Next() {
		var id int64
		var label string
		if err := rows.Scan(&id, &label); err != nil {
			return nil, nil, err
		}
		key := strings.ToLower(strings.TrimSpace(label))
		if l := ids[key]; len(l) == 0 || l[len(l)-1] != id {
			ids[key] = append(l, id)
		}
		names[key] = strings.TrimSpace(label)
	}
	return ids, names, rows.Err()
}

func (s *Store) dismissedPatterns(ctx context.Context, userID int64) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key FROM dismissed_patterns WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		m[k] = true
	}
	return m, rows.Err()
}

// DismissPattern hides a hint, or with "kind:<kind>" all of a kind.
func (s *Store) DismissPattern(ctx context.Context, userID int64, key string) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 300 {
		return invalid("invalid_pattern", nil, "pattern key: 1 to 300 characters")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO dismissed_patterns (user_id, key, dismissed_at) VALUES (?, ?, ?)
		ON CONFLICT DO NOTHING`, userID, key, s.stamp())
	return err
}

// RestorePatterns shows all dismissed hints again.
func (s *Store) RestorePatterns(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM dismissed_patterns WHERE user_id = ?`, userID)
	return err
}

var patternMoods = []string{"positive", "negative"}

func moodShares(list []patternEntry) map[string]float64 {
	m := map[string]float64{}
	if len(list) == 0 {
		return m
	}
	for _, e := range list {
		m[e.mood]++
	}
	for k := range m {
		m[k] /= float64(len(list))
	}
	return m
}

func percent(f float64) int { return int(math.Round(f * 100)) }

// skew reports the mood clearly more common in a group than overall.
func skew(group []patternEntry, overall map[string]float64) (mood string, share float64, ok bool) {
	if len(group) < minGroup {
		return "", 0, false
	}
	shares := moodShares(group)
	for _, m := range patternMoods {
		if shares[m] >= minShare && shares[m]-overall[m] >= minLift && shares[m] > share {
			mood, share, ok = m, shares[m], true
		}
	}
	return mood, share, ok
}

func groupMoods(kind, param string, groups map[string][]int64, names map[string]string,
	byID map[int64]patternEntry, overall map[string]float64) []Pattern {
	var out []Pattern
	for key, ids := range groups {
		group := make([]patternEntry, 0, len(ids))
		for _, id := range ids {
			group = append(group, byID[id])
		}
		mood, share, ok := skew(group, overall)
		if !ok {
			continue
		}
		label := key
		if names != nil {
			label = names[key]
		}
		out = append(out, Pattern{Key: kind + ":" + key + ":" + mood, Kind: kind, score: share - overall[mood],
			Params: map[string]any{param: label, "mood": mood, "percent": percent(share), "count": len(group)}})
	}
	return out
}

func weekdayMoods(entries []patternEntry, offset time.Duration, overall map[string]float64) []Pattern {
	days := map[time.Weekday][]patternEntry{}
	for _, e := range entries {
		d := e.recorded.Add(offset).Weekday()
		days[d] = append(days[d], e)
	}
	var out []Pattern
	for d, group := range days {
		mood, share, ok := skew(group, overall)
		if !ok {
			continue
		}
		out = append(out, Pattern{Key: fmt.Sprintf("%s:%d:%s", PatternWeekdayMood, d, mood), Kind: PatternWeekdayMood,
			score:  share - overall[mood],
			Params: map[string]any{"weekday": int(d), "mood": mood, "percent": percent(share), "count": len(group)}})
	}
	return out
}

func moodChange(entries []patternEntry, now time.Time) []Pattern {
	var recent, before []patternEntry
	for _, e := range entries {
		age := now.Sub(e.recorded)
		switch {
		case age < 0:
		case age < 30*24*time.Hour:
			recent = append(recent, e)
		case age < 120*24*time.Hour:
			before = append(before, e)
		}
	}
	if len(recent) < minRecent || len(before) < minBefore {
		return nil
	}
	r, b := moodShares(recent), moodShares(before)
	var out []Pattern
	for _, m := range patternMoods {
		diff := r[m] - b[m]
		if math.Abs(diff) < minChange {
			continue
		}
		dir := "more"
		if diff < 0 {
			dir = "less"
		}
		out = append(out, Pattern{Key: PatternMoodChange + ":" + m + ":" + dir + ":" + now.Format("2006-01"),
			Kind: PatternMoodChange, score: math.Abs(diff),
			Params: map[string]any{"mood": m, "direction": dir, "recent": percent(r[m]), "before": percent(b[m])}})
	}
	return out
}

func timesOfDay(entries []patternEntry, offset time.Duration) []Pattern {
	if len(entries) < minTimed {
		return nil
	}
	parts := map[string]int{}
	for _, e := range entries {
		switch h := e.spoken.Add(offset).Hour(); {
		case h >= 5 && h < 11:
			parts["morning"]++
		case h >= 11 && h < 17:
			parts["afternoon"]++
		case h >= 17 && h < 23:
			parts["evening"]++
		default:
			parts["night"]++
		}
	}
	var out []Pattern
	for part, n := range parts {
		share := float64(n) / float64(len(entries))
		if share >= minShare {
			out = append(out, Pattern{Key: PatternTimeOfDay + ":" + part, Kind: PatternTimeOfDay, score: share,
				Params: map[string]any{"part": part, "percent": percent(share)}})
		}
	}
	return out
}

var yearPattern = regexp.MustCompile(`\d{3,4}`)

// firstYear is the earliest year a GEDCOM period names, as written.
func firstYear(period string) (int, bool) {
	first := 0
	for _, y := range yearPattern.FindAllString(period, -1) {
		n, _ := strconv.Atoi(y)
		if first == 0 || n < first {
			first = n
		}
	}
	return first, first != 0
}

// decadeGaps are the decades between the earliest memory and the last
// full decade that no memory tells about, the earliest first.
func decadeGaps(entries []patternEntry, now time.Time) []Pattern {
	told := map[int]bool{}
	first, count := 0, 0
	for _, e := range entries {
		if e.kind != "memory" {
			continue
		}
		y, ok := firstYear(e.period)
		if !ok || y > now.Year() {
			continue
		}
		count++
		d := y / 10 * 10
		told[d] = true
		if first == 0 || d < first {
			first = d
		}
	}
	var out []Pattern
	if count < minMemories {
		return out
	}
	last := now.Year()/10*10 - 10
	for d := first; d <= last; d += 10 {
		if !told[d] {
			out = append(out, Pattern{Key: fmt.Sprintf("%s:%d", PatternDecadeGap, d), Kind: PatternDecadeGap,
				score: float64(-d), Params: map[string]any{"decade": d}})
		}
	}
	return out
}

// absent finds people often named in diary entries who were not named
// for weeks. Memories do not count: someone who died is told about in
// them, and should not be called missing.
func absent(persons map[string][]int64, names map[string]string, byID map[int64]patternEntry, now time.Time) []Pattern {
	var out []Pattern
	for key, ids := range persons {
		var last time.Time
		weeks := map[string]bool{}
		n := 0
		for _, id := range ids {
			e := byID[id]
			if e.kind != "diary" {
				continue
			}
			n++
			y, w := e.recorded.ISOWeek()
			weeks[fmt.Sprint(y, w)] = true
			if e.recorded.After(last) {
				last = e.recorded
			}
		}
		since := now.Sub(last)
		if n < minAbsentCount || len(weeks) < minAbsentWeeks || since < absentAfter || since > absentUntil {
			continue
		}
		out = append(out, Pattern{Key: PatternAbsent + ":" + key + ":" + last.Format(time.DateOnly), Kind: PatternAbsent,
			score:  float64(n),
			Params: map[string]any{"name": names[key], "weeks": int(since / (7 * 24 * time.Hour)), "count": n}})
	}
	return out
}
