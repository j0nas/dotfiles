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

// schtasks repeats its header per folder and doesn't escape quotes inside a field.
func TestParseSchtasks(t *testing.T) {
	const header = `"HostName","TaskName","Last Result","Task To Run","Scheduled Task State","Schedule Type","Start Time","Repeat: Every"` + "\r\n"
	out := header +
		`"PC","\Client","267009","cmd.exe /c ""C:\Program Files\x.exe" -s "C:\x.conf" >> "C:\x.log" 2>&1"","Enabled","At logon time","N/A","N/A"` + "\r\n" +
		header +
		`"PC","\Microsoft\Windows\Foo","0","foo.exe","Enabled","Daily","04:30:00","Disabled"` + "\r\n" +
		`"PC","\Keepalive","1","conhost.exe --headless","Enabled","At logon time","N/A","N/A"` + "\r\n"
	jobs := parseSchtasks(out)
	if len(jobs) != 2 {
		t.Fatalf("got %d jobs, want 2: %+v", len(jobs), jobs)
	}
	if j := jobs[0]; j.Name != "Client" || j.State != "loaded" || j.Schedule != "at login" || j.Backup != "" { // attachBackups skips a row that has one
		t.Errorf("got %+v", j)
	}
	if j := jobs[1]; j.Name != "Keepalive" || j.State != "failed" {
		t.Errorf("got %+v", j)
	}
}
