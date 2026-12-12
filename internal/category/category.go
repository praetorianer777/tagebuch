// Package category holds the vocabularies of an entry's classification
// beyond mood and family: whether it is a diary entry or a memory, the
// period a memory is about, the places it names and its topics.
package category

import (
	"slices"
	"strings"
)

// The kinds of entry. A diary entry is about the speaker's present, a
// memory recounts the past, usually long before the recording.
const (
	KindDiary  = "diary"
	KindMemory = "memory"
)

// Kinds are the valid kinds, the default first.
var Kinds = []string{KindDiary, KindMemory}

// ValidKind reports whether k is one of Kinds.
func ValidKind(k string) bool { return slices.Contains(Kinds, k) }

// Topics are the fixed topics an entry can have, in the order the app
// offers them. The web app translates them.
var Topics = []string{
	"children", "family", "work", "health", "school", "travel",
	"celebration", "home", "friends", "hobby", "history", "everyday",
}

// MaxTopics and MaxPlaces limit how many topics and places an entry keeps.
const (
	MaxTopics = 3
	MaxPlaces = 5
	// MaxPlaceLength is the longest place name, in characters.
	MaxPlaceLength = 100
)

// ValidTopic reports whether t is one of Topics.
func ValidTopic(t string) bool { return slices.Contains(Topics, t) }

// CleanTopics drops duplicates and keeps the order. It returns the first
// value that is not one of Topics as unknown, and the rest without it.
func CleanTopics(in []string) (out []string, unknown string) {
	out = []string{}
	for _, t := range in {
		t = strings.TrimSpace(t)
		switch {
		case !ValidTopic(t):
			if unknown == "" {
				unknown = t
			}
		case !slices.Contains(out, t):
			out = append(out, t)
		}
	}
	return out, unknown
}

// CleanPlaces trims the names, collapses inner white space and drops empty
// names and those that repeat an earlier one, ignoring case.
func CleanPlaces(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, p := range in {
		p = strings.Join(strings.Fields(p), " ")
		key := strings.ToLower(p)
		if p == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}
