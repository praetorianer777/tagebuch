package ai

import (
	"strings"
	"unicode"
)

// commonWords are frequent words that occur in only one of the languages,
// enough to tell a spoken diary entry's language from a few sentences.
var commonWords = map[string][]string{
	"German": {"und", "ich", "nicht", "ist", "ein", "eine", "mit", "auf", "wir", "heute", "hat", "war", "das",
		"der", "den", "dem", "mir", "mich", "auch", "noch", "sie", "haben", "habe", "wieder", "oder", "aber"},
	"English": {"and", "the", "is", "was", "with", "we", "today", "have", "has", "not", "my", "it", "that", "of",
		"to", "she", "he", "they", "but", "again", "this"},
	"French": {"et", "je", "le", "la", "les", "est", "avec", "nous", "aujourd", "pas", "une", "mais", "elle",
		"il", "ils", "mon", "ma", "ce"},
	"Spanish": {"y", "yo", "el", "los", "las", "es", "con", "hoy", "pero", "una", "mi", "que", "fue", "muy",
		"ella", "nosotros"},
	"Italian": {"e", "io", "il", "gli", "è", "con", "oggi", "non", "ma", "una", "mio", "mia", "che", "sono",
		"lei", "noi"},
	"Dutch": {"en", "ik", "het", "een", "niet", "met", "wij", "vandaag", "heeft", "maar", "mijn", "zij",
		"ook", "nog", "van"},
	"Polish": {"i", "ja", "nie", "jest", "się", "z", "dzisiaj", "dziś", "ale", "był", "była", "mój", "moja",
		"to", "na"},
}

var wordLanguages = func() map[string][]string {
	m := map[string][]string{}
	for lang, words := range commonWords {
		for _, w := range words {
			m[w] = append(m[w], lang)
		}
	}
	return m
}()

// language guesses the language of text, or returns "" when it is unclear.
// Small models wrote English titles for German entries when the prompt only
// asked for "the language of the entry"; naming it fixes that.
func language(text string) string {
	counts := map[string]int{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		for _, lang := range wordLanguages[w] {
			counts[lang]++
		}
	}
	best, first, second := "", 0, 0
	for lang, n := range counts {
		switch {
		case n > first:
			best, first, second = lang, n, first
		case n > second:
			second = n
		}
	}
	if first < 2 || first < 2*second {
		return ""
	}
	return best
}
