package engine

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Gate2Instance is check 25: does the instance name this definition, and do
// its start and end fit the definition's window? The date itself is not
// checked against `recurrence`, which stays in words.
func Gate2Instance(c Contest, in Instance) []Problem {
	var out []Problem
	bad := func(path, format string, args ...any) {
		out = append(out, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
	}
	if want := fmt.Sprintf("acd:%s@%d", c.Identity.UUID, c.Version); in.Contest != want {
		bad("/contest", "names %s, the definition is %s", in.Contest, want)
	}
	w := c.Schedule.Window
	if w == nil {
		bad("/start_utc", "the definition has no schedule.window to check against")
		return out
	}
	start, err := parseUTC(in.StartUTC)
	if err != nil {
		bad("/start_utc", "%v", err)
	}
	end, err2 := parseUTC(in.EndUTC)
	if err2 != nil {
		bad("/end_utc", "%v", err2)
	}
	if err != nil || err2 != nil {
		return out
	}

	if !onEdge(start, w.Start) || start.Second() != 0 {
		bad("/start_utc", "%s is not %s %s", start.Format("Monday 15:04:05"), w.Start.Weekday, w.Start.Time)
	}
	if !onEdge(end, w.End) || end.Second() != 59 {
		bad("/end_utc", "%s is not %s %s:59", end.Format("Monday 15:04:05"), w.End.Weekday, w.End.Time)
	}
	d, err := fixedDuration(w.Duration)
	if err != nil {
		bad("/end_utc", "window duration %s: %v", w.Duration, err)
	} else if after := end.Add(time.Second); !start.Add(d).Equal(after) {
		bad("/end_utc", "start plus %s is %s, but one second after the end is %s",
			w.Duration, start.Add(d).Format(time.RFC3339), after.Format(time.RFC3339))
	}
	return out
}

func onEdge(t time.Time, e WindowEdge) bool {
	return strings.EqualFold(t.Weekday().String(), e.Weekday) && t.Format("15:04") == e.Time
}

func parseUTC(s string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02T15:04Z", "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a UTC timestamp", s)
}

var fixedPattern = regexp.MustCompile(`^P(?:([0-9]+)D)?(?:T(?:([0-9]+)H)?(?:([0-9]+)M)?(?:([0-9]+)S)?)?$`)

// fixedDuration reads an ISO 8601 duration made of days, hours, minutes and
// seconds. Years and months have no fixed length and are refused.
func fixedDuration(s string) (time.Duration, error) {
	m := fixedPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("not a fixed length")
	}
	var d time.Duration
	for i, unit := range []time.Duration{24 * time.Hour, time.Hour, time.Minute, time.Second} {
		if m[i+1] != "" {
			n, _ := strconv.Atoi(m[i+1])
			d += time.Duration(n) * unit
		}
	}
	return d, nil
}
