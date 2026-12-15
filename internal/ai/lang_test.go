package ai

import (
	"strings"
	"testing"
)

func TestLanguage(t *testing.T) {
	for text, want := range map[string]string{
		"Heute war ich mit Marie beim Arzt, und sie ist umgezogen.":           "German",
		"Today I went to the doctor with my wife and she is moving house.":        "English",
		"Aujourd'hui je suis allé chez le médecin avec ma femme et elle est…": "French",
		"Vandaag ben ik met mijn vrouw naar de dokter geweest en het gaat.":   "Dutch",
		"Marie, Paul, Greta.": "",
		"":                   "",
	} {
		if got := language(text); got != want {
			t.Errorf("language(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestPromptNamesLanguage(t *testing.T) {
	if p := promptFor("Heute war ich mit Marie beim Arzt, und sie ist umgezogen."); !strings.Contains(p,
		"at most six words, in German, the language of the entry.") {
		t.Fatalf("prompt without German:\n%s", p)
	}
	if p := promptFor("Marie."); !strings.Contains(p, "at most six words, in the language of the entry.") ||
		strings.Contains(p, "%s") {
		t.Fatalf("prompt for an unclear language:\n%s", p)
	}
}
