package store

import (
	"testing"
	"time"
)

var patternNow = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func daysAgo(id int64, days int, mood, kind string) patternEntry {
	t := patternNow.Add(-time.Duration(days) * 24 * time.Hour)
	return patternEntry{id: id, recorded: t, spoken: t, mood: mood, kind: kind}
}

func TestGroupMoodsNeedsEnoughEntriesAndALift(t *testing.T) {
	var all []patternEntry
	byID := map[int64]patternEntry{}
	marie := []int64{}
	for i := range int64(20) {
		mood := "informative"
		if i < 7 {
			mood = "positive"
		}
		e := daysAgo(i+1, int(i), mood, "diary")
		all = append(all, e)
		byID[e.id] = e
		if i < 6 {
			marie = append(marie, e.id)
		}
	}
	overall := moodShares(all)
	got := groupMoods(PatternPersonMood, "name", map[string][]int64{"marie": marie, "jürgen": marie[:5]},
		map[string]string{"marie": "Marie", "jürgen": "Jürgen"}, byID, overall)
	if len(got) != 1 || got[0].Params["name"] != "Marie" || got[0].Params["mood"] != "positive" ||
		got[0].Params["percent"] != 100 || got[0].Key != "person_mood:marie:positive" {
		t.Fatalf("got %+v", got)
	}
	// Everyone positive: a person who is too says nothing.
	for i := range all {
		all[i].mood = "positive"
		byID[all[i].id] = all[i]
	}
	if got := groupMoods(PatternPersonMood, "name", map[string][]int64{"marie": marie}, nil, byID, moodShares(all)); len(got) != 0 {
		t.Fatalf("no lift: %+v", got)
	}
}

func TestMoodChange(t *testing.T) {
	var list []patternEntry
	for i := range 8 {
		list = append(list, daysAgo(int64(i), i*3, "negative", "diary"))
	}
	for i := range 15 {
		list = append(list, daysAgo(int64(100+i), 35+i*5, "positive", "diary"))
	}
	got := moodChange(list, patternNow)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	for _, p := range got {
		if p.Params["mood"] == "positive" && (p.Params["direction"] != "less" || p.Params["recent"] != 0 ||
			p.Params["before"] != 100 || p.Key != "mood_change:positive:less:2026-12") {
			t.Fatalf("positive: %+v", p)
		}
	}
	if got := moodChange(list[1:], patternNow); len(got) != 0 {
		t.Fatalf("too few recent entries: %+v", got)
	}
}

func TestTimesOfDayUseTheLocalHour(t *testing.T) {
	var list []patternEntry
	for i := range 10 {
		e := daysAgo(int64(i), i, "positive", "diary")
		e.spoken = time.Date(2026, 12, 1, 19, 30, 0, 0, time.UTC) // 20:30 in Berlin
		list = append(list, e)
	}
	got := timesOfDay(list, time.Hour)
	if len(got) != 1 || got[0].Params["part"] != "evening" || got[0].Params["percent"] != 100 {
		t.Fatalf("got %+v", got)
	}
	if got := timesOfDay(list, 4*time.Hour); got[0].Params["part"] != "night" {
		t.Fatalf("shifted: %+v", got)
	}
}

func TestDecadeGaps(t *testing.T) {
	mem := func(period string) patternEntry {
		e := daysAgo(1, 1, "positive", "memory")
		e.period = period
		return e
	}
	list := []patternEntry{mem("1962"), mem("ABT 1968"), mem("BET 1985 AND 1987"), mem(""), daysAgo(9, 1, "", "diary")}
	got := decadeGaps(list, patternNow)
	var decades []any
	for _, p := range got {
		decades = append(decades, p.Params["decade"])
	}
	// 1970, 1990, 2000 and 2010; the current decade is not over yet.
	if len(decades) != 4 || decades[0] != 1970 || decades[3] != 2010 {
		t.Fatalf("decades %v", decades)
	}
	if got := decadeGaps(list[:2], patternNow); len(got) != 0 {
		t.Fatalf("too few memories: %+v", got)
	}
}

func TestAbsentCountsOnlyDiaryEntriesOfRecentMonths(t *testing.T) {
	byID := map[int64]patternEntry{}
	var greta, opa, recent []int64
	for i := range int64(5) {
		g := daysAgo(i+1, 60+int(i)*8, "positive", "diary")
		o := daysAgo(i+10, 60+int(i)*8, "positive", "memory")
		r := daysAgo(i+20, int(i)*8, "positive", "diary")
		byID[g.id], byID[o.id], byID[r.id] = g, o, r
		greta, opa, recent = append(greta, g.id), append(opa, o.id), append(recent, r.id)
	}
	got := absent(map[string][]int64{"greta": greta, "opa": opa, "lisa": recent},
		map[string]string{"greta": "Greta", "opa": "Opa", "lisa": "Lisa"}, byID, patternNow)
	if len(got) != 1 || got[0].Params["name"] != "Greta" || got[0].Params["weeks"] != 8 {
		t.Fatalf("got %+v", got)
	}
}
