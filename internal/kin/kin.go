// Package kin maps how a person was mentioned ("Uroma Gertrud", "my wife",
// "Grandpa Joe") to their relation to the speaker. It knows German and
// English kinship words.
//
// The language model only finds the mentions: when asked for the relation
// itself it shifted generations (Opa became the father, Uroma the
// grandmother) in eval/, while this word list made no such mistake.
package kin

import (
	"slices"
	"strings"
	"unicode"
)

// Unknown is the relation of a mention without a kinship word; the user
// picks the right one when confirming the entry.
const Unknown = "unknown"

// Relations are all relations an entry may carry, in the order the app
// offers them.
var Relations = []string{
	"father", "mother", "partner", "son", "daughter", "child", "brother", "sister",
	"grandfather", "grandmother", "great-grandfather", "great-grandmother",
	"great-great-grandfather", "great-great-grandmother",
	"grandson", "granddaughter", "uncle", "aunt", "cousin", "nephew", "niece",
	"father-in-law", "mother-in-law", "brother-in-law", "sister-in-law",
	"pet", "other", Unknown,
}

// Valid reports whether r is one of Relations.
func Valid(r string) bool { return slices.Contains(Relations, r) }

// Refines reports whether specific says more about the same person than
// general: son or daughter than child, any relation than other or
// unknown. A group such as "die Kinder" only knows its members as
// children, which must not undo that one of them is a son.
func Refines(specific, general string) bool {
	switch {
	case specific == general || !Valid(specific):
		return false
	case general == "child":
		return specific == "son" || specific == "daughter"
	case general == "other":
		return specific != Unknown
	case general == Unknown:
		return true
	}
	return false
}

var ancestors = map[string]string{
	"oma": "grandmother", "omi": "grandmother", "großmutter": "grandmother", "großmama": "grandmother",
	"opa": "grandfather", "opi": "grandfather", "großvater": "grandfather", "großpapa": "grandfather",
	"grandma": "grandmother", "granny": "grandmother", "grandmother": "grandmother", "nana": "grandmother",
	"grandpa": "grandfather", "granddad": "grandfather", "grandfather": "grandfather", "gramps": "grandfather",
}

var words = map[string]string{
	"papa": "father", "papas": "father", "vater": "father", "vaters": "father", "vati": "father", "paps": "father",
	"mama": "mother", "mamas": "mother", "mutter": "mother", "mutti": "mother",
	"ehefrau": "partner", "ehemann": "partner", "partner": "partner", "partnerin": "partner",
	"sohn": "son", "tochter": "daughter", "kind": "child", "kinder": "child",
	"bruder": "brother", "schwester": "sister",
	"enkel": "grandson", "enkelin": "granddaughter",
	"onkel": "uncle", "tante": "aunt",
	"cousin": "cousin", "cousine": "cousin", "kusine": "cousin",
	"neffe": "nephew", "nichte": "niece",
	"schwiegervater": "father-in-law", "schwiegerpapa": "father-in-law",
	"schwiegermutter": "mother-in-law", "schwiegermama": "mother-in-law",
	"schwager": "brother-in-law", "schwägerin": "sister-in-law",
	"hund": "pet", "hündin": "pet", "katze": "pet", "kater": "pet",
	"pferd": "pet", "kaninchen": "pet", "hase": "pet", "meerschweinchen": "pet",

	"dad": "father", "daddy": "father", "father": "father", "pa": "father",
	"mom": "mother", "mum": "mother", "mommy": "mother", "mummy": "mother", "mother": "mother", "ma": "mother",
	"wife": "partner", "husband": "partner", "spouse": "partner",
	"son": "son", "daughter": "daughter", "child": "child", "children": "child", "kids": "child",
	"brother": "brother", "sister": "sister",
	"grandson": "grandson", "granddaughter": "granddaughter",
	"uncle": "uncle", "aunt": "aunt", "auntie": "aunt",
	"nephew": "nephew", "niece": "niece",
	"father-in-law": "father-in-law", "mother-in-law": "mother-in-law",
	"brother-in-law": "brother-in-law", "sister-in-law": "sister-in-law",
	"dog": "pet", "puppy": "pet", "cat": "pet", "kitten": "pet", "horse": "pet", "rabbit": "pet",
	"bunny": "pet", "hamster": "pet",
}

// Someone else's relative ("ihre Mutter", "his mom") is not the speaker's.
var otherPossessives = []string{"ihr", "ihre", "ihrer", "sein", "seine", "seiner", "deren", "dessen",
	"his", "her", "their", "its"}

func tokens(mention string) []string {
	return strings.FieldsFunc(strings.ToLower(mention), func(r rune) bool {
		return !unicode.IsLetter(r) && r != '-'
	})
}

// RelationOf returns the relation a mention names, or Unknown.
func RelationOf(mention string) string {
	toks := tokens(mention)
	if len(toks) == 0 || slices.Contains(otherPossessives, toks[0]) {
		return Unknown
	}
	greats := 0
	for i, t := range toks {
		if t == "great" {
			greats++
			continue
		}
		if rel, ok := ancestor(t); ok {
			rel = strings.Repeat("great-", greats) + rel
			if !Valid(rel) {
				return Unknown
			}
			return rel
		}
		greats = 0
		if (t == "frau" || t == "mann") && i > 0 && (toks[i-1] == "meine" || toks[i-1] == "mein") {
			return "partner"
		}
		if rel, ok := words[t]; ok {
			return rel
		}
	}
	return Unknown
}

// ancestor reads "uroma", "ur-ur-opa", "urgroßvater", "great-grandma": each
// "ur" or "great" adds a generation.
func ancestor(token string) (string, bool) {
	gens := 0
	rest := token
	for {
		rest = strings.TrimPrefix(rest, "-")
		if rel, ok := ancestors[rest]; ok {
			return strings.Repeat("great-", gens) + rel, true
		}
		after, ok := strings.CutPrefix(rest, "ur")
		if !ok {
			after, ok = strings.CutPrefix(rest, "great")
		}
		if !ok {
			return "", false
		}
		rest = after
		gens++
	}
}

var notNames = []string{"mein", "meine", "meinem", "meinen", "meiner", "unser", "unsere", "unserem", "unseren",
	"unserer", "der", "die", "das", "dem", "den", "des", "klein", "kleine", "kleiner", "kleinen", "alte", "alter",
	"liebe", "lieber",
	"my", "our", "the", "little", "old", "dear", "great"}

// NameOf returns the capitalized words of a mention that are neither
// kinship words nor articles: "Oma Hilde" gives "Hilde", "unser Hund Bello"
// gives "Bello", "Grandpa Joe" gives "Joe". The model often leaves the name
// empty even when the mention contains it.
func NameOf(mention string) string {
	var name []string
	for _, f := range strings.Fields(mention) {
		word := strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && r != '-' })
		if word == "" {
			continue
		}
		first := []rune(word)[0]
		lower := strings.ToLower(word)
		if !unicode.IsUpper(first) || slices.Contains(notNames, lower) || slices.Contains(otherPossessives, lower) {
			continue
		}
		if _, ok := ancestor(lower); ok {
			continue
		}
		if _, ok := words[lower]; ok || lower == "frau" || lower == "mann" {
			continue
		}
		name = append(name, word)
	}
	return strings.Join(name, " ")
}

// Covered is r and every relation it refines: the relations under which one
// author may have listed the same person.
func Covered(r string) []string {
	out := []string{r}
	for _, g := range Relations {
		if Refines(r, g) {
			out = append(out, g)
		}
	}
	return out
}
