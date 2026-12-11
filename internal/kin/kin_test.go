package kin

import "testing"

func TestRelationOf(t *testing.T) {
	cases := map[string]string{
		"Papa":                 "vater",
		"Papas alte Uhr":       "vater",
		"Mama":                 "mutter",
		"Opa":                  "grossvater",
		"Oma":                  "grossmutter",
		"Uroma Gertrud":        "urgrossmutter",
		"Ur-Ur-Opa Karl":       "ururgrossvater",
		"Urgroßvater":          "urgrossvater",
		"Großmama":             "grossmutter",
		"Tante Inge":           "tante",
		"Onkel Peter":          "onkel",
		"Cousin Max":           "cousin",
		"meine Frau":           "partner",
		"mein Mann":            "partner",
		"Frau Müller":          Unknown,
		"mein Bruder Jonas":    "bruder",
		"meine Schwester":      "schwester",
		"Meine Tochter":        "tochter",
		"Mein Sohn":            "sohn",
		"die Kinder":           "kind",
		"unser Hund Bello":     "haustier",
		"Schwiegermama":        "schwiegermutter",
		"Schwägerin Sarah":     "schwaegerin",
		"ihre Mutter":          Unknown,
		"seine Oma":            Unknown,
		"Greta":                 Unknown,
		"der Kleine":           Unknown,
		"Urlaubsbekanntschaft": Unknown,
		"":                     Unknown,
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
		"Oma Hilde":         "Hilde",
		"Uroma Gertrud":     "Gertrud",
		"unser Hund Bello":  "Bello",
		"Greta":              "Greta",
		"Tante Inge":        "Inge",
		"Meine Frau":        "",
		"Papa":              "",
		"Der Kleine":        "",
		"mein Bruder Jonas": "Jonas",
		"Cousin Max":        "Max",
		"Anna-Greta":         "Anna-Greta",
	}
	for mention, want := range cases {
		if got := NameOf(mention); got != want {
			t.Errorf("NameOf(%q) = %q, want %q", mention, got, want)
		}
	}
}
