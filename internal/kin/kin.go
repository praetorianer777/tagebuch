// Package kin maps how a person was mentioned ("Uroma Gertrud", "meine
// Frau") to their relation to the speaker.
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
const Unknown = "unbekannt"

// Relations are all relations an entry may carry, in the order the app
// offers them.
var Relations = []string{
	"vater", "mutter", "partner", "sohn", "tochter", "kind", "bruder", "schwester",
	"grossvater", "grossmutter", "urgrossvater", "urgrossmutter", "ururgrossvater", "ururgrossmutter",
	"enkel", "enkelin", "onkel", "tante", "cousin", "cousine", "neffe", "nichte",
	"schwiegervater", "schwiegermutter", "schwager", "schwaegerin",
	"haustier", "sonstige", Unknown,
}

// Valid reports whether r is one of Relations.
func Valid(r string) bool { return slices.Contains(Relations, r) }

var ancestors = map[string]string{
	"oma": "grossmutter", "omi": "grossmutter", "großmutter": "grossmutter", "großmama": "grossmutter",
	"opa": "grossvater", "opi": "grossvater", "großvater": "grossvater", "großpapa": "grossvater",
}

var words = map[string]string{
	"papa": "vater", "papas": "vater", "vater": "vater", "vaters": "vater", "vati": "vater", "paps": "vater",
	"mama": "mutter", "mamas": "mutter", "mutter": "mutter", "mutti": "mutter",
	"ehefrau": "partner", "ehemann": "partner", "partner": "partner", "partnerin": "partner",
	"sohn": "sohn", "tochter": "tochter", "kind": "kind", "kinder": "kind",
	"bruder": "bruder", "schwester": "schwester",
	"enkel": "enkel", "enkelin": "enkelin",
	"onkel": "onkel", "tante": "tante",
	"cousin": "cousin", "cousine": "cousine", "kusine": "cousine",
	"neffe": "neffe", "nichte": "nichte",
	"schwiegervater": "schwiegervater", "schwiegerpapa": "schwiegervater",
	"schwiegermutter": "schwiegermutter", "schwiegermama": "schwiegermutter",
	"schwager": "schwager", "schwägerin": "schwaegerin",
	"hund": "haustier", "hündin": "haustier", "katze": "haustier", "kater": "haustier",
	"pferd": "haustier", "kaninchen": "haustier", "hase": "haustier", "meerschweinchen": "haustier",
}

// Someone else's relative ("ihre Mutter") is not the speaker's.
var otherPossessives = []string{"ihr", "ihre", "ihrer", "sein", "seine", "seiner", "deren", "dessen"}

// RelationOf returns the relation a mention names, or Unknown.
func RelationOf(mention string) string {
	tokens := strings.FieldsFunc(strings.ToLower(mention), func(r rune) bool {
		return !unicode.IsLetter(r) && r != '-'
	})
	if len(tokens) == 0 || slices.Contains(otherPossessives, tokens[0]) {
		return Unknown
	}
	for i, t := range tokens {
		if rel, ok := ancestor(t); ok {
			return rel
		}
		if (t == "frau" || t == "mann") && i > 0 && (tokens[i-1] == "meine" || tokens[i-1] == "mein") {
			return "partner"
		}
		if rel, ok := words[t]; ok {
			return rel
		}
	}
	return Unknown
}

// ancestor reads "uroma", "ur-ur-opa", "urgroßvater": each "ur" adds a
// generation.
func ancestor(token string) (string, bool) {
	gens := 0
	rest := token
	for {
		rest = strings.TrimPrefix(rest, "-")
		if rel, ok := ancestors[rest]; ok {
			return strings.Repeat("ur", gens) + rel, true
		}
		after, ok := strings.CutPrefix(rest, "ur")
		if !ok {
			return "", false
		}
		rest = after
		gens++
	}
}

var notNames = []string{"mein", "meine", "meinem", "meinen", "meiner", "unser", "unsere", "unserem", "unseren",
	"unserer", "der", "die", "das", "dem", "den", "des", "klein", "kleine", "kleiner", "kleinen", "alte", "alter",
	"liebe", "lieber"}

// NameOf returns the capitalized words of a mention that are neither
// kinship words nor articles: "Oma Hilde" gives "Hilde", "unser Hund Bello"
// gives "Bello". The model often leaves the name empty even when the
// mention contains it.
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
