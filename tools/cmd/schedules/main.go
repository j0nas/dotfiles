// Command schedules lists every scheduled or background job Jonas runs, live,
// across his machines (the Mac, the Hermes VPS, the media server and the Windows
// desktop), one row per job: where it runs, its schedule, whether it is loaded,
// its last exit code, and where its definition is backed up (chezmoi, a git
// repo, or NONE). Run it after creating any job to confirm it shows up and is
// not NONE. ~/.claude/rules/schedules.md tells agents to.
//
// Sources: Mac launchd plists and crontab; on the VPS and the media server the
// user crontab and systemd timers (plus Hermes' own cron jobs.json on the VPS);
// on Windows the Task Scheduler. An unreachable host prints one "unreachable"
// row and the rest carry on. Claude cloud scheduled tasks can't be listed from a
// script (see the footer).
//
// Host details are private and read from ~/.claude/secrets: seedbox.json (the
// media server login) and schedules.json (the rest, see config below). The
// media server only takes a password, which ssh gets through SSH_ASKPASS
// pointing back at this binary.
//
//	schedules          table
//	schedules --json   machine-readable
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

// config is ~/.claude/secrets/schedules.json:
//
//	{"hermes": "user@host", "stationary": {"user": "...", "hosts": ["name.local", "ip"], "key": "~/.ssh/key"},
//	 "backup_dirs": ["~/projects"]}
//
// backup_dirs, and this dotfiles repo, are searched for a committed copy of a
// job's definition file.
type config struct {
	Hermes     string `json:"hermes"`
	Stationary struct {
		User  string   `json:"user"`
		Hosts []string `json:"hosts"`
		Key   string   `json:"key"`
	} `json:"stationary"`
	BackupDirs []string `json:"backup_dirs"`
}

// Job is one row.
type Job struct {
	Machine  string `json:"machine"`
	Name     string `json:"name"`
	Schedule string `json:"schedule"`
	State    string `json:"state"`
	LastExit string `json:"last_exit"`
	Backup   string `json:"backup"`
	// file names to look for when finding the definition's backup; not output.
	defFiles []string
	defPath  string
}

var home = os.Getenv("HOME")

func main() {
	if pw := os.Getenv("SCHEDULES_ASKPASS_PW"); pw != "" && len(os.Args) > 1 && strings.Contains(os.Args[1], "assword") {
		fmt.Println(pw)
		return
	}
	asJSON := flag.Bool("json", false, "print JSON")
	flag.Parse()

	var cfg config
	readJSON(filepath.Join(home, ".claude/secrets/schedules.json"), &cfg)
	if len(cfg.BackupDirs) == 0 {
		cfg.BackupDirs = []string{"~/Desktop/projects"}
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		jobs []Job
	)
	add := func(j []Job) { mu.Lock(); jobs = append(jobs, j...); mu.Unlock() }
	run := func(f func() []Job) { wg.Add(1); go func() { defer wg.Done(); add(f()) }() }
	run(func() []Job { return macJobs() })
	run(func() []Job { return remoteJobs("hermes", hermesTarget(cfg)) })
	run(func() []Job { return remoteJobs("seedbox", seedboxTarget()) })
	run(func() []Job { return windowsJobs(cfg) })
	wg.Wait()

	attachBackups(jobs, cfg)
	order := map[string]int{"mac": 0, "hermes": 1, "seedbox": 2, "stationary": 3}
	sort.SliceStable(jobs, func(i, j int) bool {
		a, b := jobs[i], jobs[j]
		if a.Machine != b.Machine {
			return order[a.Machine] < order[b.Machine]
		}
		return a.Name < b.Name
	})

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(jobs)
		return
	}
	printTable(jobs)
}

func printTable(jobs []Job) {
	tty := false
	if fi, err := os.Stdout.Stat(); err == nil {
		tty = fi.Mode()&os.ModeCharDevice != 0
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "MACHINE\tJOB\tSCHEDULE\tSTATE\tEXIT\tBACKED UP")
	var none []string
	for _, j := range jobs {
		b := j.Backup
		if b == "NONE" {
			none = append(none, j.Machine+":"+j.Name)
			b = "NONE  <-- not in any repo"
			if tty {
				b = "\x1b[1;31m" + b + "\x1b[0m"
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", j.Machine, j.Name, j.Schedule, j.State, dash(j.LastExit), dash(b))
	}
	w.Flush()
	fmt.Printf("\n%d jobs, %d with no backup.\n", len(jobs), len(none))
	fmt.Println("Claude cloud scheduled tasks are not listed here: check `/schedule list`.")
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// ---------- helpers ----------

func readJSON(path string, v any) bool {
	b, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(b, v) == nil
}

func expand(p string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func tilde(p string) string {
	if strings.HasPrefix(p, home+"/") {
		return "~" + p[len(home):]
	}
	return p
}

func sh(timeout time.Duration, env []string, stdin string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	return out.String(), err
}

func unreachable(machine, why string) []Job {
	return []Job{{Machine: machine, Name: "(host)", Schedule: "-", State: "unreachable", LastExit: why, Backup: "-"}}
}

func every(secs int) string {
	switch {
	case secs%3600 == 0:
		return fmt.Sprintf("every %dh", secs/3600)
	case secs%60 == 0:
		return fmt.Sprintf("every %dm", secs/60)
	}
	return fmt.Sprintf("every %ds", secs)
}

var days = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

// ---------- Mac ----------

func macJobs() []Job {
	uid := strconv.Itoa(os.Getuid())
	disabled := map[string]bool{}
	if out, _ := sh(5*time.Second, nil, "", "launchctl", "print-disabled", "gui/"+uid); out != "" {
		for _, m := range regexp.MustCompile(`"([^"]+)"\s*=>\s*(\w+)`).FindAllStringSubmatch(out, -1) {
			disabled[m[1]] = m[2] == "disabled" || m[2] == "true"
		}
	}
	var files []string
	for _, d := range []string{home + "/Library/LaunchAgents", "/Library/LaunchAgents", "/Library/LaunchDaemons"} {
		m, _ := filepath.Glob(d + "/*.plist")
		files = append(files, m...)
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		jobs []Job
	)
	for _, f := range files {
		base := strings.TrimSuffix(filepath.Base(f), ".plist")
		if strings.HasPrefix(base, "com.apple.") {
			continue
		}
		wg.Add(1)
		go func(f, base string) {
			defer wg.Done()
			j := macJob(f, base, uid, disabled)
			mu.Lock()
			jobs = append(jobs, j)
			mu.Unlock()
		}(f, base)
	}
	wg.Wait()
	jobs = append(jobs, crontabJobs("mac", "")...)
	return jobs
}

func macJob(path, label, uid string, disabled map[string]bool) Job {
	j := Job{Machine: "mac", Name: label, defPath: path, defFiles: []string{filepath.Base(path)}, State: "loaded"}
	var p map[string]any
	if out, err := sh(5*time.Second, nil, "", "plutil", "-convert", "json", "-o", "-", path); err == nil {
		json.Unmarshal([]byte(out), &p)
	}
	j.Schedule = plistSchedule(p)
	domain := "gui/" + uid
	if strings.HasPrefix(path, "/Library/LaunchDaemons") {
		domain = "system"
	}
	out, err := sh(5*time.Second, nil, "", "launchctl", "print", domain+"/"+label)
	switch {
	case disabled[label]:
		j.State = "disabled"
	case err != nil:
		j.State = "not loaded"
		if domain == "system" {
			j.State = "unknown (needs root)"
		}
	}
	if err == nil {
		if m := regexp.MustCompile(`last exit (?:code|status) = (-?\d+)`).FindStringSubmatch(out); m != nil {
			j.LastExit = m[1]
			if m[1] != "0" && !regexp.MustCompile(`\bstate = running`).MatchString(out) && j.State == "loaded" {
				j.State = "failed"
			}
		}
	}
	return j
}

func plistSchedule(p map[string]any) string {
	var parts []string
	if v, ok := p["StartInterval"].(float64); ok {
		parts = append(parts, every(int(v)))
	}
	switch c := p["StartCalendarInterval"].(type) {
	case map[string]any:
		parts = append(parts, calDict(c))
	case []any:
		var ss []string
		for _, e := range c {
			if m, ok := e.(map[string]any); ok {
				ss = append(ss, calDict(m))
			}
		}
		if len(ss) > 3 {
			ss = append(ss[:3], fmt.Sprintf("+%d more", len(ss)-3))
		}
		parts = append(parts, strings.Join(ss, ", "))
	}
	if _, ok := p["WatchPaths"]; ok {
		parts = append(parts, "on file change")
	}
	if _, ok := p["QueueDirectories"]; ok {
		parts = append(parts, "on queue dir")
	}
	ka := false
	switch k := p["KeepAlive"].(type) {
	case bool:
		ka = k
	case map[string]any:
		ka = true
	}
	if ka {
		parts = append([]string{"always on"}, parts...)
	} else if len(parts) == 0 {
		if rl, _ := p["RunAtLoad"].(bool); rl {
			parts = append(parts, "at login")
		} else {
			parts = append(parts, "manual")
		}
	}
	return strings.Join(parts, ", ")
}

func calDict(m map[string]any) string {
	n := func(k string) (int, bool) { v, ok := m[k].(float64); return int(v), ok }
	h, hok := n("Hour")
	mi, _ := n("Minute")
	t := fmt.Sprintf("%02d:%02d", h, mi)
	if !hok {
		t = fmt.Sprintf("hourly :%02d", mi)
	}
	if d, ok := n("Weekday"); ok {
		return days[d%7] + " " + t
	}
	if d, ok := n("Day"); ok {
		return fmt.Sprintf("monthly day %d %s", d, t)
	}
	if hok {
		return "daily " + t
	}
	return t
}

// ---------- crontab ----------

var cronEnv = regexp.MustCompile(`^\w+=`)

func crontabJobs(machine, text string) []Job {
	if machine == "mac" {
		text, _ = sh(5*time.Second, nil, "", "crontab", "-l")
	}
	var jobs []Job
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") || cronEnv.MatchString(l) {
			continue
		}
		f := strings.Fields(l)
		var sched, cmd string
		if strings.HasPrefix(f[0], "@") && len(f) > 1 {
			sched, cmd = map[string]string{"@reboot": "at boot", "@daily": "daily 00:00", "@hourly": "hourly", "@weekly": "weekly", "@monthly": "monthly"}[f[0]], strings.Join(f[1:], " ")
			if sched == "" {
				sched = f[0]
			}
		} else if len(f) > 5 {
			sched, cmd = cronHuman(f[:5]), strings.Join(f[5:], " ")
		} else {
			continue
		}
		jobs = append(jobs, Job{Machine: machine, Name: "cron: " + cronLabel(cmd), Schedule: sched, State: "loaded", Backup: "NONE"})
	}
	return jobs
}

func cronHuman(f []string) string {
	min, hour, dom, mon, dow := f[0], f[1], f[2], f[3], f[4]
	num := func(s string) (int, bool) { n, err := strconv.Atoi(s); return n, err == nil }
	if hour == "*" && dom == "*" && mon == "*" && dow == "*" {
		if min == "*" {
			return "every minute"
		}
		if s, ok := strings.CutPrefix(min, "*/"); ok {
			return "every " + s + "m"
		}
		if n, ok := num(min); ok {
			return fmt.Sprintf("hourly :%02d", n)
		}
	}
	mi, ok1 := num(min)
	h, ok2 := num(hour)
	if ok1 && ok2 && mon == "*" {
		t := fmt.Sprintf("%02d:%02d", h, mi)
		if dom == "*" {
			if dow == "*" {
				return "daily " + t
			}
			return cronDays(dow) + " " + t
		}
		if d, ok := num(dom); ok && dow == "*" {
			return fmt.Sprintf("monthly day %d %s", d, t)
		}
	}
	return strings.Join(f, " ")
}

func cronDays(s string) string {
	name := func(x string) string {
		if n, err := strconv.Atoi(x); err == nil {
			return days[n%7]
		}
		return x
	}
	parts := strings.Split(s, ",")
	for i, p := range parts {
		if a, b, ok := strings.Cut(p, "-"); ok {
			parts[i] = name(a) + "-" + name(b)
		} else {
			parts[i] = name(p)
		}
	}
	return strings.Join(parts, ",")
}

func cronLabel(cmd string) string {
	toks := strings.Fields(cmd)
	for _, t := range toks {
		switch filepath.Ext(t) {
		case ".py", ".sh", ".js", ".rb", ".pl":
			return filepath.Base(t)
		}
	}
	for i, t := range toks {
		if t == "-m" && i+1 < len(toks) {
			s := toks[i+1]
			for _, f := range toks[i+2:] {
				if strings.HasPrefix(f, "--") {
					s += " " + f
					break
				}
			}
			return s
		}
	}
	switch toks[0] {
	case "for", "cd", "if", "[":
		if len(cmd) > 30 {
			return cmd[:30] + "..."
		}
		return cmd
	}
	return filepath.Base(toks[0])
}

// ---------- remote Linux hosts ----------

type target struct {
	args []string // ssh args including destination
	env  []string
	err  string
}

func sshOpts() []string {
	return []string{"-o", "ConnectTimeout=5", "-o", "BatchMode=yes"}
}

func hermesTarget(cfg config) target {
	if cfg.Hermes == "" {
		return target{err: "no hermes host in schedules.json"}
	}
	return target{args: append(sshOpts(), cfg.Hermes)}
}

func seedboxTarget() target {
	var s struct{ Host, User, Pass string }
	var raw map[string]any
	if !readJSON(filepath.Join(home, ".claude/secrets/seedbox.json"), &raw) {
		return target{err: "no seedbox.json"}
	}
	s.Host, _ = raw["ssh_host"].(string)
	s.User, _ = raw["ssh_username"].(string)
	s.Pass, _ = raw["ssh_password"].(string)
	self, _ := os.Executable()
	return target{
		args: []string{"-o", "ConnectTimeout=5", "-o", "PreferredAuthentications=password", "-o", "PubkeyAuthentication=no",
			"-o", "NumberOfPasswordPrompts=1", "-o", "StrictHostKeyChecking=accept-new", s.User + "@" + s.Host},
		env: []string{"SSH_ASKPASS=" + self, "SSH_ASKPASS_REQUIRE=force", "SCHEDULES_ASKPASS_PW=" + s.Pass, "DISPLAY=:0"},
	}
}

// probe runs on the remote host under python3 and prints one JSON object.
const probe = `
import json, os, glob, re, subprocess, sys
def run(c):
    return subprocess.run(c, shell=True, capture_output=True, text=True).stdout
def props(c):
    return dict(l.split("=", 1) for l in run(c).splitlines() if "=" in l)
user = len(sys.argv) > 1 and sys.argv[1] == "user"
out = {"crontab": run("crontab -l 2>/dev/null")}
sc = "systemctl --user" if user else "systemctl"
d = os.path.expanduser("~/.config/systemd/user") if user else "/etc/systemd/system"
timers = []
for f in sorted(glob.glob(d + "/*.timer")):
    u = os.path.basename(f)
    p = props(sc + " show " + u + " -p ActiveState -p UnitFileState -p TimersCalendar -p TimersMonotonic -p LastTriggerUSec -p Unit")
    svc = p.get("Unit") or u[:-6] + ".service"
    s = props(sc + " show " + svc + " -p Result -p ExecMainStatus")
    cal = re.findall(r"OnCalendar=([^;}]*)", p.get("TimersCalendar", ""))
    mono = re.findall(r"(On\w+)=([^;}]*)", p.get("TimersMonotonic", ""))
    timers.append({"unit": u, "enabled": p.get("UnitFileState", ""), "active": p.get("ActiveState", ""),
        "calendar": [c.strip() for c in cal], "monotonic": [[a, b.strip()] for a, b in mono],
        "last": p.get("LastTriggerUSec", ""), "result": s.get("Result", ""), "status": s.get("ExecMainStatus", "")})
out["timers"] = timers
try:
    jobs = json.loads(run("sudo -n cat /opt/hermes/data/cron/jobs.json 2>/dev/null") or "{}").get("jobs", [])
    out["hermes_jobs"] = [{"name": j.get("name"), "schedule": j.get("schedule_display") or (j.get("schedule") or {}).get("display"),
        "enabled": j.get("enabled"), "state": j.get("state"), "last_status": j.get("last_status"), "last_run_at": j.get("last_run_at")} for j in jobs]
except Exception:
    out["hermes_jobs"] = []
print(json.dumps(out))
`

type probeOut struct {
	Crontab string `json:"crontab"`
	Timers  []struct {
		Unit      string     `json:"unit"`
		Enabled   string     `json:"enabled"`
		Active    string     `json:"active"`
		Calendar  []string   `json:"calendar"`
		Monotonic [][]string `json:"monotonic"`
		Last      string     `json:"last"`
		Result    string     `json:"result"`
		Status    string     `json:"status"`
	} `json:"timers"`
	HermesJobs []struct {
		Name       string `json:"name"`
		Schedule   string `json:"schedule"`
		Enabled    *bool  `json:"enabled"`
		State      string `json:"state"`
		LastStatus string `json:"last_status"`
	} `json:"hermes_jobs"`
}

func remoteJobs(machine string, t target) []Job {
	if t.err != "" {
		return unreachable(machine, t.err)
	}
	mode := ""
	if machine == "seedbox" {
		mode = "user" // Ultra.cc: no root, the user's own systemd instance
	}
	args := append(append([]string{}, t.args...), "python3 - "+mode)
	out, err := sh(25*time.Second, t.env, probe, "ssh", args...)
	var p probeOut
	if err != nil || json.Unmarshal([]byte(out), &p) != nil {
		return unreachable(machine, "ssh failed")
	}
	jobs := crontabJobs(machine, p.Crontab)
	for _, tm := range p.Timers {
		j := Job{Machine: machine, Name: tm.Unit, defFiles: []string{tm.Unit}, State: "loaded"}
		var s []string
		for _, c := range tm.Calendar {
			s = append(s, calendarHuman(c))
		}
		for _, m := range tm.Monotonic {
			s = append(s, strings.TrimPrefix(m[0], "On")+" "+m[1])
		}
		j.Schedule = strings.Join(s, ", ")
		switch {
		case tm.Enabled == "disabled" || tm.Active != "active":
			j.State = "disabled"
		case tm.Result != "" && tm.Result != "success":
			j.State = "failed"
		}
		j.LastExit = tm.Status
		jobs = append(jobs, j)
	}
	for _, h := range p.HermesJobs {
		j := Job{Machine: machine, Name: "hermes: " + h.Name, Schedule: h.Schedule, State: "loaded", LastExit: h.LastStatus, Backup: "NONE"}
		switch {
		case h.Enabled != nil && !*h.Enabled:
			j.State = "disabled"
		case h.LastStatus != "" && h.LastStatus != "ok":
			j.State = "failed"
		}
		jobs = append(jobs, j)
	}
	return jobs
}

var calRe = regexp.MustCompile(`^(?:(\S+) )?\*-\*-\* (\d\d:\d\d):00$`)

func calendarHuman(c string) string {
	if m := calRe.FindStringSubmatch(c); m != nil {
		if m[1] == "" {
			return "daily " + m[2]
		}
		return m[1] + " " + m[2]
	}
	return c
}

// ---------- Windows ----------

func windowsJobs(cfg config) []Job {
	s := cfg.Stationary
	if s.User == "" || len(s.Hosts) == 0 {
		return unreachable("stationary", "no stationary entry in schedules.json")
	}
	// Try every known address at once; the first answer wins.
	res := make(chan string, len(s.Hosts))
	for _, h := range s.Hosts {
		go func(h string) {
			out, err := sh(20*time.Second, nil, "", "ssh", "-i", expand(s.Key), "-o", "ConnectTimeout=5", "-o", "BatchMode=yes",
				s.User+"@"+h, "schtasks /query /fo csv /v")
			if err != nil {
				out = ""
			}
			res <- out
		}(h)
	}
	var out string
	for range s.Hosts {
		if out = <-res; out != "" {
			break
		}
	}
	if out == "" {
		return unreachable("stationary", "ssh failed")
	}
	jobs := parseSchtasks(out)
	if len(jobs) == 0 {
		return unreachable("stationary", "can't read the schtasks output")
	}
	return jobs
}

// parseSchtasks reads `schtasks /query /fo csv /v`, which repeats its header row
// per folder. It quotes every field but doesn't escape quotes inside one, so
// encoding/csv refuses it (or, with LazyQuotes, shifts the columns).
func parseSchtasks(out string) []Job {
	var rows [][]string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if len(l) > 1 && l[0] == '"' && l[len(l)-1] == '"' {
			rows = append(rows, strings.Split(l[1:len(l)-1], `","`))
		}
	}
	var hdr map[string]int
	seen := map[string]bool{}
	var jobs []Job
	for _, r := range rows {
		if len(r) > 1 && r[1] == "TaskName" {
			hdr = map[string]int{}
			for i, c := range r {
				hdr[c] = i
			}
			continue
		}
		if hdr == nil {
			continue
		}
		get := func(k string) string {
			if i, ok := hdr[k]; ok && i < len(r) {
				return strings.TrimSpace(r[i])
			}
			return ""
		}
		name := get("TaskName")
		if name == "" || strings.HasPrefix(name, `\Microsoft\`) || seen[name] {
			continue
		}
		seen[name] = true
		j := Job{Machine: "stationary", Name: strings.TrimPrefix(name, `\`), State: "loaded", Backup: "NONE"}
		j.defFiles = []string{j.Name + ".xml"}
		j.Schedule = winSchedule(get)
		if get("Scheduled Task State") == "Disabled" {
			j.State = "disabled"
		}
		if lr := get("Last Result"); lr != "" {
			j.LastExit = lr
			switch lr {
			case "0", "267009", "267011", "267014":
			default:
				if j.State == "loaded" {
					j.State = "failed"
				}
			}
		}
		jobs = append(jobs, j)
	}
	return jobs
}

func winSchedule(get func(string) string) string {
	typ := get("Schedule Type")
	start := get("Start Time")
	if i := strings.LastIndex(start, ":"); i > 4 { // 04:30:00 -> 04:30
		start = start[:i]
	}
	var s string
	switch {
	case strings.Contains(typ, "logon"):
		s = "at login"
	case strings.Contains(typ, "start up"):
		s = "at boot"
	case typ == "Daily":
		s = "daily " + start
	case typ == "Weekly":
		s = "weekly " + get("Days") + " " + start
	case typ == "Monthly":
		s = "monthly " + start
	default:
		s = strings.ToLower(typ)
		if typ == "" || strings.HasPrefix(typ, "N/A") || strings.Contains(typ, "Scheduling data is not available") {
			s = "on event/manual"
		}
	}
	if r := get("Repeat: Every"); r != "" && r != "N/A" && r != "Disabled" && r != "None" {
		s += ", repeat every " + strings.TrimSpace(r)
	}
	return s
}

// ---------- backups ----------

// attachBackups fills Job.Backup for jobs whose definition is a file: chezmoi if
// `chezmoi managed` lists it, else a git repo that tracks a file of that name
// (searched in backup_dirs), else the directory holding a copy, else NONE.
func attachBackups(jobs []Job, cfg config) {
	managed := map[string]bool{}
	if out, err := sh(10*time.Second, nil, "", "chezmoi", "managed", "--path-style", "absolute"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			managed[l] = true
		}
	}
	names := map[string]bool{}
	for _, j := range jobs {
		for _, f := range j.defFiles {
			names[f] = true
		}
	}
	found := map[string][]string{}
	if len(names) > 0 {
		args := []string{}
		for _, d := range append([]string{"~/.local/share/chezmoi"}, cfg.BackupDirs...) {
			args = append(args, expand(d))
		}
		args = append(args, "-maxdepth", "5", "(", "-name", "node_modules", "-o", "-name", ".git", "-o", "-name", "Library", ")", "-prune", "-o", "(")
		first := true
		for n := range names {
			if !first {
				args = append(args, "-o")
			}
			first = false
			args = append(args, "-name", n)
		}
		args = append(args, ")", "-print")
		out, _ := sh(10*time.Second, nil, "", "find", args...)
		for _, p := range strings.Split(out, "\n") {
			if p != "" {
				found[filepath.Base(p)] = append(found[filepath.Base(p)], p)
			}
		}
	}
	for i := range jobs {
		j := &jobs[i]
		if j.Backup != "" {
			continue
		}
		j.Backup = "NONE"
		if j.defPath != "" && managed[j.defPath] {
			j.Backup = "chezmoi"
			continue
		}
		var plain string
		for _, f := range j.defFiles {
			for _, p := range found[f] {
				dir := filepath.Dir(p)
				if _, err := sh(5*time.Second, nil, "", "git", "-C", dir, "ls-files", "--error-unmatch", filepath.Base(p)); err == nil {
					root, _ := sh(5*time.Second, nil, "", "git", "-C", dir, "rev-parse", "--show-toplevel")
					j.Backup = "git: " + tilde(strings.TrimSpace(root))
					goto next
				}
				plain = "copy in " + tilde(dir) + " (not git)"
			}
		}
		if plain != "" {
			j.Backup = plain
		}
	next:
	}
}
