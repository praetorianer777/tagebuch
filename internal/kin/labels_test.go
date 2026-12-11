package kin

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// The web app offers the relations from its own list; it must match the
// one the server validates against, in the same order.
func TestWebLabelsMatch(t *testing.T) {
	src, err := os.ReadFile("../../web/src/lib/labels.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)export const relations = \[(.*?)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no relations list in web/src/lib/labels.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([a-z-]+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	if !slices.Equal(web, Relations) {
		t.Fatalf("web/src/lib/labels.ts relations\n  %v\nwant\n  %v", web, Relations)
	}
}
