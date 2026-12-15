package store

import (
	"context"
	"fmt"
	"time"
)

// MoodCounts counts confirmed entries by mood.
type MoodCounts struct {
	Positive    int `json:"positive"`
	Negative    int `json:"negative"`
	Informative int `json:"informative"`
}

func (c *MoodCounts) add(mood string, n int) {
	switch mood {
	case "positive":
		c.Positive += n
	case "negative":
		c.Negative += n
	case "informative":
		c.Informative += n
	}
}

// DayMoods are the moods of one day's entries.
type DayMoods struct {
	Day string `json:"day"`
	MoodCounts
}

// KeyMoods are the moods of the entries with one topic or person.
type KeyMoods struct {
	Key string `json:"key"`
	MoodCounts
}

// MoodStats is how an account's entries felt over a stretch of time.
type MoodStats struct {
	// Days lists the days with entries, oldest first.
	Days    []DayMoods `json:"days"`
	Topics  []KeyMoods `json:"topics"`
	Persons []KeyMoods `json:"persons"`
}

// MoodStats counts the moods of an account's confirmed entries recorded
// from from up to before to, by the day they were recorded on at
// offsetMinutes east of UTC, by topic and by the people most often named.
func (s *Store) MoodStats(ctx context.Context, userID int64, from, to time.Time, offsetMinutes int) (MoodStats,
	error) {
	shift := fmt.Sprintf("%+d minutes", offsetMinutes)
	cond := `e.user_id = ? AND e.status = ? AND e.recorded_at >= ? AND e.recorded_at < ?`
	args := []any{userID, StatusConfirmed, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)}
	st := MoodStats{Days: []DayMoods{}, Topics: []KeyMoods{}, Persons: []KeyMoods{}}

	err := s.grouped(ctx, `SELECT date(e.recorded_at, ?) AS k, e.mood, count(*) FROM entries e WHERE `+cond+`
		GROUP BY k, e.mood ORDER BY k`, append([]any{shift}, args...), func(k string) *MoodCounts {
		if n := len(st.Days); n == 0 || st.Days[n-1].Day != k {
			st.Days = append(st.Days, DayMoods{Day: k})
		}
		return &st.Days[len(st.Days)-1].MoodCounts
	})
	if err != nil {
		return st, err
	}
	topics := map[string]int{}
	err = s.grouped(ctx, `SELECT t.topic, e.mood, count(*) FROM entries e JOIN entry_topics t ON t.entry_id = e.id
		WHERE `+cond+` GROUP BY t.topic, e.mood ORDER BY t.topic`, args, func(k string) *MoodCounts {
		i, ok := topics[k]
		if !ok {
			i = len(st.Topics)
			topics[k] = i
			st.Topics = append(st.Topics, KeyMoods{Key: k})
		}
		return &st.Topics[i].MoodCounts
	})
	if err != nil {
		return st, err
	}
	persons := map[string]int{}
	err = s.grouped(ctx, `SELECT p.name, e.mood, count(DISTINCT e.id) FROM entries e
		JOIN entry_persons p ON p.entry_id = e.id
		WHERE `+cond+` AND p.name <> '' AND p.name IN (SELECT p2.name FROM entries e
			JOIN entry_persons p2 ON p2.entry_id = e.id WHERE `+cond+` AND p2.name <> ''
			GROUP BY p2.name ORDER BY count(DISTINCT e.id) DESC, p2.name LIMIT 10)
		GROUP BY p.name, e.mood ORDER BY p.name`, append(append([]any{}, args...), args...),
		func(k string) *MoodCounts {
			i, ok := persons[k]
			if !ok {
				i = len(st.Persons)
				persons[k] = i
				st.Persons = append(st.Persons, KeyMoods{Key: k})
			}
			return &st.Persons[i].MoodCounts
		})
	return st, err
}

// grouped reads rows of key, mood and count into the counts at returns for
// each key.
func (s *Store) grouped(ctx context.Context, query string, args []any, at func(key string) *MoodCounts) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key, mood string
		var n int
		if err := rows.Scan(&key, &mood, &n); err != nil {
			return err
		}
		at(key).add(mood, n)
	}
	return rows.Err()
}
