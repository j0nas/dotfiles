package main

import (
	"strings"
	"testing"
)

func TestCronHuman(t *testing.T) {
	for in, want := range map[string]string{
		"*/15 * * * *": "every 15m",
		"0 4 * * 0":    "Sun 04:00",
		"23 9 * * 2-4": "Tue-Thu 09:23",
		"37 5 * * *":   "daily 05:37",
		"7 4 1 * *":    "monthly day 1 04:07",
	} {
		if got := cronHuman(strings.Fields(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestPlistSchedule(t *testing.T) {
	cases := []struct {
		p    map[string]any
		want string
	}{
		{map[string]any{"StartInterval": 600.0}, "every 10m"},
		{map[string]any{"StartCalendarInterval": map[string]any{"Hour": 4.0, "Minute": 30.0}}, "daily 04:30"},
		{map[string]any{"KeepAlive": true, "RunAtLoad": true}, "always on"},
		{map[string]any{"RunAtLoad": true}, "at login"},
	}
	for _, c := range cases {
		if got := plistSchedule(c.p); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
