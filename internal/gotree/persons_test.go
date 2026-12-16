package gotree

import (
	"testing"

	"github.com/praetorianer777/tagebuch/internal/kin"
)

func blood(up, down int) Relationship {
	return Relationship{Kind: "blood", Kinship: &Kinship{Up: up, Down: down}}
}

func TestFits(t *testing.T) {
	spouse := Relationship{Kind: "spouse"}
	cases := []struct {
		relation, sex string
		r             Relationship
		want          bool
	}{
		{"father", "M", blood(1, 0), true},
		{"father", "F", blood(1, 0), false},
		{"father", "U", blood(1, 0), true},
		{"father", "M", blood(2, 0), false},
		{"mother", "F", blood(1, 0), true},
		{"grandmother", "F", blood(2, 0), true},
		{"great-grandmother", "F", blood(2, 0), false},
		{"great-grandmother", "F", blood(3, 0), true},
		{"great-great-grandfather", "M", blood(4, 0), true},
		{"child", "F", blood(0, 1), true},
		{"son", "F", blood(0, 1), false},
		{"granddaughter", "F", blood(0, 2), true},
		{"sister", "F", blood(1, 1), true},
		{"uncle", "M", blood(2, 1), true},
		{"uncle", "M", Relationship{Kind: "spouse_of_relative", Kinship: &Kinship{Up: 2, Down: 1}}, true},
		{"niece", "F", blood(1, 2), true},
		{"cousin", "M", blood(2, 2), true},
		{"cousin", "M", blood(3, 2), true},
		{"cousin", "M", blood(1, 1), false},
		{"partner", "F", spouse, true},
		{"partner", "F", blood(1, 1), false},
		{"mother-in-law", "F", Relationship{Kind: "relative_of_spouse", Kinship: &Kinship{Up: 1}}, true},
		{"mother-in-law", "F", blood(1, 0), false},
		{"brother-in-law", "M", Relationship{Kind: "spouse_of_relative", Kinship: &Kinship{Up: 1, Down: 1}}, true},
		{"brother-in-law", "M", Relationship{Kind: "relative_of_spouse", Kinship: &Kinship{Up: 1, Down: 1}}, true},
		{kin.Unknown, "F", blood(3, 2), true},
		{kin.Unknown, "F", Relationship{Kind: "none"}, true},
		{kin.Unknown, "F", Relationship{Kind: "self"}, false},
		{"other", "M", Relationship{Kind: "none"}, true},
		{"pet", "U", blood(0, 1), false},
		{"father", "M", Relationship{Kind: "blood"}, false},
	}
	for _, c := range cases {
		if got := Fits(c.relation, c.sex, c.r); got != c.want {
			t.Errorf("Fits(%s, %s, %+v) = %v", c.relation, c.sex, c.r, got)
		}
	}
}

func TestFitsCoversEveryRelation(t *testing.T) {
	for _, r := range kin.Relations {
		if _, ok := shapes[r]; !ok && r != "cousin" && r != "pet" && r != "other" && r != kin.Unknown {
			t.Errorf("relation %q has no GoTree shape", r)
		}
	}
}

func TestYear(t *testing.T) {
	for date, want := range map[string]int{
		"12 MAR 1950": 1950, "ABT 1950": 1950, "BET 1948 AND 1950": 1948, "MAR 812": 812, "": 0, "ABT": 0,
	} {
		if got := Year(date); got != want {
			t.Errorf("Year(%q) = %d, want %d", date, got, want)
		}
	}
}
