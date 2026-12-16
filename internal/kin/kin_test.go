package kin

import (
	"slices"
	"testing"
)

func TestRelationOf(t *testing.T) {
	cases := map[string]string{
		"Papa":                 "father",
		"Papas alte Uhr":       "father",
		"Mama":                 "mother",
		"Opa":                  "grandfather",
		"Oma":                  "grandmother",
		"Uroma Gertrud":        "great-grandmother",
		"Ur-Ur-Opa Karl":       "great-great-grandfather",
		"Urgroßvater":          "great-grandfather",
		"Großmama":             "grandmother",
		"Tante Inge":           "aunt",
		"Onkel Peter":          "uncle",
		"Cousin Max":           "cousin",
		"meine Frau":           "partner",
		"mein Mann":            "partner",
		"Frau Müller":          Unknown,
		"mein Bruder Jonas":    "brother",
		"meine Schwester":      "sister",
		"Meine Tochter":        "daughter",
		"Mein Sohn":            "son",
		"die Kinder":           "child",
		"unser Hund Bello":     "pet",
		"Schwiegermama":        "mother-in-law",
		"Schwägerin Sarah":     "sister-in-law",
		"ihre Mutter":          Unknown,
		"seine Oma":            Unknown,
		"Greta":                Unknown,
		"der Kleine":           Unknown,
		"Urlaubsbekanntschaft": Unknown,
		"":                     Unknown,
		"Ur-Ur-Ur-Opa":         Unknown,
		"Mom":                  "mother",
		"my dad":               "father",
		"Grandpa Joe":          "grandfather",
		"great-grandma Rose":   "great-grandmother",
		"Great Grandpa":        "great-grandfather",
		"great great grandma":  "great-great-grandmother",
		"my wife":              "partner",
		"his mom":              "unknown",
		"Aunt Mary":            "aunt",
		"my sister-in-law":     "sister-in-law",
		"our dog Max":          "pet",
		"Mrs Miller":           Unknown,
	}
	for mention, want := range cases {
		if got := RelationOf(mention); got != want {
			t.Errorf("RelationOf(%q) = %q, want %q", mention, got, want)
		}
		if !Valid(want) {
			t.Errorf("%q is not in Relations", want)
		}
	}
}

func TestNameOf(t *testing.T) {
	cases := map[string]string{
		"Oma Hilde":          "Hilde",
		"Uroma Gertrud":      "Gertrud",
		"unser Hund Bello":   "Bello",
		"Greta":              "Greta",
		"Tante Inge":         "Inge",
		"Meine Frau":         "",
		"Papa":               "",
		"Der Kleine":         "",
		"mein Bruder Jonas":  "Jonas",
		"Cousin Max":         "Max",
		"Anna-Greta":         "Anna-Greta",
		"Grandpa Joe":        "Joe",
		"great-grandma Rose": "Rose",
		"My Wife":            "",
		"our dog Max":        "Max",
	}
	for mention, want := range cases {
		if got := NameOf(mention); got != want {
			t.Errorf("NameOf(%q) = %q, want %q", mention, got, want)
		}
	}
}

func TestRefines(t *testing.T) {
	for _, c := range []struct {
		specific, general string
		want              bool
	}{
		{"son", "child", true},
		{"daughter", "child", true},
		{"child", "son", false},
		{"son", "son", false},
		{"grandson", "child", false},
		{"father", "other", true},
		{"father", Unknown, true},
		{"other", Unknown, true},
		{Unknown, "other", false},
		{"", "child", false},
	} {
		if got := Refines(c.specific, c.general); got != c.want {
			t.Errorf("Refines(%q, %q) = %v", c.specific, c.general, got)
		}
	}
}

func TestCovered(t *testing.T) {
	for r, want := range map[string][]string{
		"son":     {"son", "child", "other", Unknown},
		"child":   {"child", "other", Unknown},
		"other":   {"other", Unknown},
		Unknown:   {Unknown},
		"partner": {"partner", "other", Unknown},
	} {
		if got := Covered(r); !slices.Equal(got, want) {
			t.Errorf("Covered(%s) = %v, want %v", r, got, want)
		}
	}
}
