package gotree

import (
	"regexp"
	"strconv"
)

// PersonRef is a person as GoTree lists them.
type PersonRef struct {
	ID         int64  `json:"id"`
	GivenNames string `json:"givenNames"`
	Surname    string `json:"surname"`
	// Sex is M, F, U (unknown) or X.
	Sex       string `json:"sex"`
	BirthDate string `json:"birthDate"`
	DeathDate string `json:"deathDate"`
}

// Kinship is the blood part of a GoTree relationship: Up generations from
// the first person to the common ancestors, then Down to the second.
type Kinship struct {
	Up       int  `json:"up"`
	Down     int  `json:"down"`
	Half     bool `json:"half"`
	Adoptive bool `json:"adoptive"`
}

// Relationship is what GoTree's /api/relationship?a=&b= says b is to a.
type Relationship struct {
	// Kind is self, blood, spouse, spouse_of_relative, relative_of_spouse
	// or none.
	Kind    string   `json:"kind"`
	Kinship *Kinship `json:"kinship"`
}

type kinShape struct {
	kind     string
	up, down int
	// sex is the sex the relation implies; "" for either.
	sex string
}

// shapes are the GoTree relationships each Tagebuch relation stands for,
// seen from the speaker. Several shapes mean any of them fits:
// a brother-in-law is the spouse's brother or the sister's husband.
var shapes = map[string][]kinShape{
	"father":                  {{"blood", 1, 0, "M"}},
	"mother":                  {{"blood", 1, 0, "F"}},
	"partner":                 {{"spouse", 0, 0, ""}},
	"son":                     {{"blood", 0, 1, "M"}},
	"daughter":                {{"blood", 0, 1, "F"}},
	"child":                   {{"blood", 0, 1, ""}},
	"brother":                 {{"blood", 1, 1, "M"}},
	"sister":                  {{"blood", 1, 1, "F"}},
	"grandfather":             {{"blood", 2, 0, "M"}},
	"grandmother":             {{"blood", 2, 0, "F"}},
	"great-grandfather":       {{"blood", 3, 0, "M"}},
	"great-grandmother":       {{"blood", 3, 0, "F"}},
	"great-great-grandfather": {{"blood", 4, 0, "M"}},
	"great-great-grandmother": {{"blood", 4, 0, "F"}},
	"grandson":                {{"blood", 0, 2, "M"}},
	"granddaughter":           {{"blood", 0, 2, "F"}},
	"uncle":                   {{"blood", 2, 1, "M"}, {"spouse_of_relative", 2, 1, "M"}},
	"aunt":                    {{"blood", 2, 1, "F"}, {"spouse_of_relative", 2, 1, "F"}},
	"nephew":                  {{"blood", 1, 2, "M"}},
	"niece":                   {{"blood", 1, 2, "F"}},
	"father-in-law":           {{"relative_of_spouse", 1, 0, "M"}},
	"mother-in-law":           {{"relative_of_spouse", 1, 0, "F"}},
	"brother-in-law":          {{"relative_of_spouse", 1, 1, "M"}, {"spouse_of_relative", 1, 1, "M"}},
	"sister-in-law":           {{"relative_of_spouse", 1, 1, "F"}, {"spouse_of_relative", 1, 1, "F"}},
}

// MayBe reports whether a person of the given sex can be the relation at
// all, before asking GoTree how they are related: a grandmother is no man.
func MayBe(relation, sex string) bool {
	if relation == "pet" {
		return false
	}
	want, ok := shapes[relation]
	if !ok || (sex != "M" && sex != "F") {
		return true
	}
	for _, w := range want {
		if w.sex == "" || w.sex == sex {
			return true
		}
	}
	return false
}

// Shaped reports whether the relation says how someone is related, so that
// GoTree's relationship can confirm it; for unknown and other only the
// name can.
func Shaped(relation string) bool {
	_, ok := shapes[relation]
	return ok || relation == "cousin"
}

// Fits reports whether a GoTree person of the given sex, related to the
// speaker as r, can be the relation a Tagebuch entry names. Unknown sex
// in GoTree fits either. Relations without a fixed shape (unknown, other)
// fit anyone but the speaker, so the name alone decides; pets fit no one.
func Fits(relation, sex string, r Relationship) bool {
	switch relation {
	case "pet":
		return false
	case "cousin":
		return r.Kind == "blood" && r.Kinship != nil && r.Kinship.Up >= 2 && r.Kinship.Down >= 2
	}
	want, ok := shapes[relation]
	if !ok {
		return r.Kind != "self"
	}
	for _, w := range want {
		if w.kind != r.Kind || (w.sex != "" && (sex == "M" || sex == "F") && sex != w.sex) {
			continue
		}
		if r.Kind == "spouse" {
			return true
		}
		if r.Kinship != nil && r.Kinship.Up == w.up && r.Kinship.Down == w.down {
			return true
		}
	}
	return false
}

var yearIn = regexp.MustCompile(`\b\d{3,4}\b`)

// Year is the first year a GEDCOM date names: "12 MAR 1950" and "ABT 1950"
// are 1950, "BET 1948 AND 1950" is 1948; 0 when it names none.
func Year(date string) int {
	y, _ := strconv.Atoi(yearIn.FindString(date))
	return y
}
