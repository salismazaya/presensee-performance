package api

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var ddmmYYRe = regexp.MustCompile(`^(\d{1,2})-(\d{1,2})-(\d{2})$`)

var dateLayouts = []string{
	"02-01-2006",
	"2006-01-02",
	"02/01/2006",
	"02-01-2006 15:04:05",
	"02 Jan 2006",
}

var zonedLayouts = []string{
	time.RFC3339,
	"2006-01-02T15:04:05Z07:00",
}

// ParseFlexibleDate accepts the date shapes the frontend sends:
// "21-03-26", "Sen, 21-03-26", "2026-03-21", RFC3339.
func ParseFlexibleDate(s string, loc *time.Location) (time.Time, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ", "); i >= 0 {
		s = strings.TrimSpace(s[i+2:])
	}

	var t time.Time
	if m := ddmmYYRe.FindStringSubmatch(s); m != nil {
		var d, mo, y int
		d = atoi(m[1])
		mo = atoi(m[2])
		y = 2000 + atoi(m[3])
		if mo < 1 || mo > 12 || d < 1 || d > 31 {
			return time.Time{}, errors.New("invalid date")
		}
		t = time.Date(y, time.Month(mo), d, 0, 0, 0, 0, loc)
		if t.Month() != time.Month(mo) || t.Day() != d {
			return time.Time{}, errors.New("invalid date")
		}
	} else {
		parsed := false
		for _, layout := range dateLayouts {
			if v, err := time.ParseInLocation(layout, s, loc); err == nil {
				t = time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, loc)
				parsed = true
				break
			}
		}
		if !parsed {
			for _, layout := range zonedLayouts {
				if v, err := time.Parse(layout, s); err == nil {
					v = v.In(loc)
					t = time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, loc)
					parsed = true
					break
				}
			}
		}
		if !parsed {
			return time.Time{}, errors.New("invalid date")
		}
	}

	if t.Year() < 2020 {
		return time.Time{}, errors.New("date before 2020")
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	if t.After(today) {
		return time.Time{}, errors.New("date in the future")
	}
	return t, nil
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// ParseDateAt parses with an explicit "today" for deterministic tests.
func ParseDateAt(s string, loc *time.Location, today time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ", "); i >= 0 {
		s = strings.TrimSpace(s[i+2:])
	}
	t, err := parseRaw(s, loc)
	if err != nil {
		return time.Time{}, err
	}
	if t.Year() < 2020 {
		return time.Time{}, errors.New("date before 2020")
	}
	td := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc)
	if t.After(td) {
		return time.Time{}, errors.New("date in the future")
	}
	return t, nil
}

func parseRaw(s string, loc *time.Location) (time.Time, error) {
	if m := ddmmYYRe.FindStringSubmatch(s); m != nil {
		d, mo, y := atoi(m[1]), atoi(m[2]), 2000+atoi(m[3])
		if mo < 1 || mo > 12 || d < 1 || d > 31 {
			return time.Time{}, errors.New("invalid date")
		}
		t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, loc)
		if t.Month() != time.Month(mo) || t.Day() != d {
			return time.Time{}, errors.New("invalid date")
		}
		return t, nil
	}
	for _, layout := range dateLayouts {
		if v, err := time.ParseInLocation(layout, s, loc); err == nil {
			return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, loc), nil
		}
	}
	for _, layout := range zonedLayouts {
		if v, err := time.Parse(layout, s); err == nil {
			v = v.In(loc)
			return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, loc), nil
		}
	}
	return time.Time{}, errors.New("invalid date")
}
