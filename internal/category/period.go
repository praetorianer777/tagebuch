package category

import (
	"errors"
	"strconv"
	"strings"
)

// ErrPeriod is returned for a period that is not a GEDCOM date.
var ErrPeriod = errors.New("not a GEDCOM date")

var months = []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}

var monthDays = []int{31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

type date struct{ day, month, year int }

func (d date) before(o date) bool {
	if d.year != o.year {
		return d.year < o.year
	}
	if d.month != o.month {
		return d.month < o.month
	}
	return d.day < o.day
}

func (d date) String() string {
	var parts []string
	if d.day > 0 {
		parts = append(parts, strconv.Itoa(d.day))
	}
	if d.month > 0 {
		parts = append(parts, months[d.month-1])
	}
	return strings.Join(append(parts, strconv.Itoa(d.year)), " ")
}

func parseNumber(s string, maxDigits int) (int, bool) {
	if s == "" || len(s) > maxDigits {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, _ := strconv.Atoi(s)
	return n, true
}

// parseDate reads "[[day] month] year".
func parseDate(tok []string) (date, bool) {
	var d date
	if len(tok) == 0 || len(tok) > 3 {
		return d, false
	}
	year, ok := parseNumber(tok[len(tok)-1], 4)
	if !ok || year == 0 {
		return d, false
	}
	d.year = year
	if len(tok) >= 2 {
		m := 0
		for i, name := range months {
			if tok[len(tok)-2] == name {
				m = i + 1
			}
		}
		if m == 0 {
			return d, false
		}
		d.month = m
	}
	if len(tok) == 3 {
		day, ok := parseNumber(tok[0], 2)
		if !ok || day < 1 || day > monthDays[d.month-1] {
			return d, false
		}
		if d.month == 2 && day == 29 && !(year%4 == 0 && (year%100 != 0 || year%400 == 0)) {
			return d, false
		}
		d.day = day
	}
	return d, true
}

func split(tok []string, word string) ([]string, []string, bool) {
	for i, t := range tok {
		if t == word {
			return tok[:i], tok[i+1:], true
		}
	}
	return tok, nil, false
}

// parsePeriod returns the canonical form and the dates a GEDCOM date
// names: one, or the two ends of a range.
func parsePeriod(s string) (string, []date, error) {
	tok := strings.Fields(strings.ToUpper(s))
	if len(tok) == 0 {
		return "", nil, nil
	}
	one := func(prefix string, rest []string) (string, []date, error) {
		d, ok := parseDate(rest)
		if !ok {
			return "", nil, ErrPeriod
		}
		if prefix != "" {
			return prefix + " " + d.String(), []date{d}, nil
		}
		return d.String(), []date{d}, nil
	}
	two := func(first, sep string, a, b []string) (string, []date, error) {
		da, okA := parseDate(a)
		db, okB := parseDate(b)
		if !okA || !okB || db.before(da) {
			return "", nil, ErrPeriod
		}
		return first + " " + da.String() + " " + sep + " " + db.String(), []date{da, db}, nil
	}
	switch tok[0] {
	case "ABT", "CAL", "EST", "BEF", "AFT", "TO":
		return one(tok[0], tok[1:])
	case "BET":
		a, b, ok := split(tok[1:], "AND")
		if !ok {
			return "", nil, ErrPeriod
		}
		return two("BET", "AND", a, b)
	case "FROM":
		a, b, ok := split(tok[1:], "TO")
		if !ok {
			return one("FROM", a)
		}
		return two("FROM", "TO", a, b)
	}
	return one("", tok)
}

// NormalizePeriod checks that s is a GEDCOM date such as "1944",
// "ABT 1940", "BET 1960 AND 1965", "FROM 1950 TO 1990", "MAY 1985" or
// "12 MAY 1985" and returns it in upper case with single spaces. The empty
// string, for an unknown period, is valid.
func NormalizePeriod(s string) (string, error) {
	out, _, err := parsePeriod(s)
	return out, err
}

// PeriodYears returns the first and the last year a valid, non-empty
// period names; ok is false otherwise.
func PeriodYears(s string) (first, last int, ok bool) {
	_, dates, err := parsePeriod(s)
	if err != nil || len(dates) == 0 {
		return 0, 0, false
	}
	return dates[0].year, dates[len(dates)-1].year, true
}
