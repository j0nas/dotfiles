package main

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

// jline is one log line.
func jline(m map[string]any) string {
	b, _ := json.Marshal(m)
	return string(b)
}

// meterLog: one 5-hour window read every 10 minutes for 4 hours, opus agents running 0 to 3
// at a time. The window rises 12 points per opus agent-hour plus 2 an hour of baseline, and
// the agents report 100k tokens each, far too few for what they cost.
func meterLog(t0, reset float64) []string {
	type run struct {
		id, model, kind string
		from, to        float64
	}
	runs := []run{
		{"a1", "opus", "implement", 0, 2},
		{"a2", "opus", "implement", 0.5, 3.5},
		{"a3", "opus", "implement", 1, 1.5},
		{"a4", "opus", "review", 2.5, 4},
	}
	var lines []string
	for _, r := range runs {
		lines = append(lines,
			jline(map[string]any{"t": t0 + r.from*3600, "kind": "start", "id": r.id, "label": r.id, "model": r.model, "task": r.kind, "ref": "x" + r.id}),
			jline(map[string]any{"t": t0 + r.to*3600, "kind": "end", "id": r.id, "tokens": 100000.0, "outcome": "merged"}))
	}
	level := 0.0
	for i := 0; i <= 29; i++ { // the last 50 minutes with no agent running
		t := t0 + float64(i)*600
		if i > 0 {
			agentH := 0.0
			for _, r := range runs {
				lo, hi := max(r.from*3600, t-600-t0), min(r.to*3600, t-t0)
				agentH += max(0, hi-lo) / 3600
			}
			level += 12*agentH + 2*600.0/3600
		}
		lines = append(lines, jline(map[string]any{"t": t, "kind": "snap", "five": level, "five_reset": reset, "week": level / 4, "week_reset": reset + 3*86400, "scoped": map[string]any{}}))
	}
	return lines
}

func TestMeterFitsPointsPerAgentHour(t *testing.T) {
	h := newHarness(t)
	h.seed(meterLog(t0, t0+5*3600)...)
	log, _ := h.a.entries()
	m := learn(log)
	if got := m.Meter.Rate["opus"]; math.Abs(got-12) > 0.3 {
		t.Errorf("opus %.2f pts per agent-hour, want 12", got)
	}
	if got := m.Meter.Base; math.Abs(got-2) > 0.5 {
		t.Errorf("baseline %.2f pts/h, want 2", got)
	}
	if !m.useMeter("opus") || m.useMeter("sonnet") {
		t.Errorf("useMeter opus %v sonnet %v: opus has 7 agent-hours, sonnet none", m.useMeter("opus"), m.useMeter("sonnet"))
	}
	// a typical opus implementer ran (2 + 3 + 0.5) / 3 hours
	five, _, src := m.cost("opus", "implement")
	if src != "meter" || math.Abs(five-12*5.5/3) > 1 {
		t.Errorf("cost %.2f from %s, want ~22 from the meter", five, src)
	}
	if _, _, src := m.cost("sonnet", "implement"); src != "tokens" {
		t.Errorf("sonnet priced from %s, want tokens", src)
	}
}

func TestMeterCountsTheStartOfANewWindow(t *testing.T) {
	// the last reading of one window, then the first of the next: the new window rose from 0
	// at its start, an hour before that reading
	end := t0 + 3600
	ivs := intervals([]Entry{
		{T: t0, Kind: "snap", Five: 50, FiveReset: ptr(end)},
		{T: end + 3600, Kind: "snap", Five: 7, FiveReset: ptr(end + 5*3600)},
	})
	if len(ivs) != 1 || ivs[0].t0 != end || ivs[0].dy != 7 {
		t.Errorf("intervals %+v, want one from %v rising 7", ivs, end)
	}
}

func TestMeterSkipsReadingsAtTheLimit(t *testing.T) {
	ivs := intervals([]Entry{
		{T: t0, Kind: "snap", Five: 90, FiveReset: ptr(t0 + 3600)},
		{T: t0 + 600, Kind: "snap", Five: 100, FiveReset: ptr(t0 + 3600)},
		{T: t0 + 1200, Kind: "snap", Five: 100, FiveReset: ptr(t0 + 3600)},
	})
	if len(ivs) != 0 {
		t.Errorf("intervals %+v: a capped reading says nothing of what agents cost", ivs)
	}
}

func TestPlanSaysWhichFitPricedIt(t *testing.T) {
	h := newHarness(t)
	h.clock = t0 + 4*3600 + 30
	h.seed(meterLog(t0, t0+5*3600)...)
	_, out, _ := h.run("plan", "opus:implement=1")
	if !strings.Contains(out, "priced from the meter: 5h points per agent-hour × the mean run") {
		t.Errorf("plan:\n%s", out)
	}
	_, out, _ = h.run("plan", "sonnet=1")
	if !strings.Contains(out, "priced from tokens: the meter hasn't seen enough") {
		t.Errorf("plan:\n%s", out)
	}
}

func TestStartLogsWhatItWasPricedAt(t *testing.T) {
	h := newHarness(t)
	h.clock = t0 + 4*3600 + 30
	h.seed(meterLog(t0, t0+5*3600)...)
	if code, _, e := h.run("start", "next", "opus", "--kind", "implement"); code != 0 {
		t.Fatal(e)
	}
	lines := h.logLines()
	var e Entry
	_ = json.Unmarshal([]byte(lines[len(lines)-1]), &e)
	if e.Est == nil || math.Abs(*e.Est-22) > 1 {
		t.Errorf("est %v, want ~22", e.Est)
	}
}

func TestRetroPutsThePlanAgainstTheMeter(t *testing.T) {
	h := newHarness(t)
	reset := t0 + 5*3600
	h.clock = reset + 600
	lines := meterLog(t0, reset)
	lines = append(lines,
		jline(map[string]any{"t": t0 + 1800, "kind": "note", "note": "check.sh took 45 min under load"}),
		jline(map[string]any{"t": t0 + 2*3600 + 60, "kind": "resume", "id": "a1"}),
		jline(map[string]any{"t": t0 + 3*3600, "kind": "end", "id": "a1", "tokens": 50000.0, "outcome": "merged"}),
	)
	h.seed(lines...)
	code, out, e := h.run("retro")
	if code != 0 {
		t.Fatal(e)
	}
	for _, want := range []string{
		"retro   5h window ",
		": used ",
		"plan    the agents' time here was priced at ",
		"(re-priced from tokens, as plan then did); the meter says they took ~",
		"agents  4 ran: 4 started, 4 finished, 1 resumed; peak 3 at once, load not sampled\n",
		"costly  a2 opus:implement \"a2\" ~",
		"notes   02:10 check.sh took 45 min under load\n",
		"try     3 agents overran ",
		"What wasted the most this window, and what one change goes in before the next batch?\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("retro lacks %q:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "\n"); n > 12 {
		t.Errorf("retro is %d lines, want about 10:\n%s", n, out)
	}
	// the same window asked for by a time inside it
	if _, out2, _ := h.run("retro", at(t0+3600).Format("2006-01-02T15:04")); out2 != out {
		t.Errorf("retro by time:\n%s\nwant\n%s", out2, out)
	}
}

func TestRetroSuggestsFewerAgentsFromTheLoad(t *testing.T) {
	r := &retroData{planned: 30, agentPts: 72, peak: 6, peakLoad: ptr(150.0), peakRun: 6, ncpu: 18}
	got := suggest(r)
	if len(got) == 0 || got[0] != "6 agents at load 150 overran 2.4×: start at most 2" {
		t.Errorf("suggest %q", got)
	}
	// load read only once the batch had gone: it says nothing of the six
	r = &retroData{planned: 30, agentPts: 72, peak: 6, peakLoad: ptr(1.4), peakRun: 1, ncpu: 18}
	if got := suggest(r); len(got) == 0 || got[0] != "6 agents overran 2.4×: start at most 4" {
		t.Errorf("suggest %q", got)
	}
	r = &retroData{planned: 30, agentPts: 31, peak: 2, used: 60, other: 25, resumes: 3}
	got = suggest(r)
	if len(got) != 2 || !strings.HasPrefix(got[0], "the main session and other use took ~25 pts (42%)") || !strings.HasPrefix(got[1], "3 resumes re-read their transcripts") {
		t.Errorf("suggest %q", got)
	}
}

// loadLog: readings with the load sampled every 5 minutes on 18 cores, an agent starting
// before each of the first few: the load is 2 plus 20 per running agent.
func loadLog(h *harness, running int) []string {
	var lines []string
	at := func(i int) float64 { return h.clock - 2400 + float64(i)*300 }
	for j := 0; j < running; j++ {
		lines = append(lines, jline(map[string]any{"t": at(j+1) - 10, "kind": "start", "id": "r" + itoa(j), "label": "r", "model": "opus", "task": "implement"}))
	}
	for i := 0; i < 8; i++ {
		n := min(i, running)
		lines = append(lines, jline(map[string]any{"t": at(i), "kind": "snap", "five": 10.0 + float64(i), "five_reset": h.clock + 7200, "week": 5.0, "week_reset": h.clock + 3*86400, "scoped": map[string]any{}, "load": 2.0 + 20*float64(n), "ncpu": 18.0}))
	}
	return lines
}

func TestPlanWarnsWhenTheMachineWouldBeOversubscribed(t *testing.T) {
	lf := &LoadFit{Ncpu: 18, Idle: 2, PerAgent: 20, Readings: 9, Now: &Entry{T: t0, Load: ptr(42.0), Ncpu: ptr(18.0)}}
	got := lf.warnLoad(2, 4, t0+60)
	want := "load    6 agents at once would put the load near 122 on 18 cores (6.8× per core; ≈ 20.0 per agent over 9 readings): start at most 1 more"
	if got != want {
		t.Errorf("warn\n%q\nwant\n%q", got, want)
	}
	if lf.warnLoad(1, 1, t0+60) != "" {
		t.Error("2 agents at load 42 on 18 cores is within loadMax per core")
	}
	if lf.warnLoad(2, 4, t0+7200) != "" {
		t.Error("a load reading two hours old says nothing of now")
	}
	lf.Hot, lf.HotHours = 1.6, 5
	if got := lf.warnLoad(2, 4, t0+60); !strings.HasSuffix(got, ". Past 4× per core the meter saw 1.6× the fitted cost") {
		t.Errorf("warn %q", got)
	}
}

func TestFitLoadFromTheReadings(t *testing.T) {
	h := newHarness(t)
	h.seed(loadLog(h, 5)...)
	log, _ := h.a.entries()
	lf := learn(log).Load
	if lf.Ncpu != 18 || lf.Readings < 5 || math.Abs(lf.PerAgent-20) > 1 || math.Abs(lf.Idle-2) > 1 {
		t.Errorf("load fit %+v", lf)
	}
}

func TestSnapshotRecordsLoadAndLiveAgents(t *testing.T) {
	h := newHarness(t)
	h.seed(jline(map[string]any{"t": h.clock - 100, "kind": "start", "id": "a1", "label": "w", "model": "opus", "task": "implement", "ref": "abc"}),
		jline(map[string]any{"t": h.clock - 90, "kind": "start", "id": "a2", "label": "w", "model": "opus", "task": "implement", "ref": "def"}))
	h.usage = usageAt(10, 5, h.clock+3600, h.clock+86400)
	h.a.load = func() (float64, float64, bool) { return 33.5, 18, true }
	var asked []string
	h.a.procs = func(refs []string) []string { asked = refs; return []string{"def"} }
	if code, _, e := h.run("status"); code != 0 {
		t.Fatal(e)
	}
	log, _ := h.a.entries()
	s := snapshots(log)[0]
	if s.Load == nil || *s.Load != 33.5 || *s.Ncpu != 18 || len(s.Procs) != 1 || s.Procs[0] != "def" || strings.Join(asked, ",") != "abc,def" {
		t.Errorf("snap %+v asked %v", s, asked)
	}
}

func TestStatusHintsAtAStall(t *testing.T) {
	h := newHarness(t)
	lines := []string{jline(map[string]any{"t": h.clock - 4000, "kind": "start", "id": "a1", "label": "w", "model": "opus", "task": "implement", "ref": "abc"})}
	for i, live := range []bool{true, false, false, false, false} {
		procs := []string{}
		if live {
			procs = []string{"abc"}
		}
		lines = append(lines, jline(map[string]any{"t": h.clock - 3600 + float64(i)*600, "kind": "snap", "five": 10.0, "five_reset": h.clock + 3600, "week": 5.0, "week_reset": h.clock + 86400, "scoped": map[string]any{}, "procs": procs}))
	}
	lines = append(lines, h.freshSnap(10, 5))
	h.seed(lines...)
	_, out, _ := h.run("status")
	if !strings.Contains(out, "hint  a1 has had no live process for 1h0m (agent-abc): if it says it's waiting on background work, check on it\n") {
		t.Errorf("status:\n%s", out)
	}
}

func TestResumeAfterTheEndRunsAgainAndAddsTokens(t *testing.T) {
	h := newHarness(t)
	h.seed(
		jline(map[string]any{"t": h.clock - 7200, "kind": "start", "id": "a1", "label": "w", "model": "opus", "task": "implement"}),
		jline(map[string]any{"t": h.clock - 3600, "kind": "end", "id": "a1", "tokens": 300000.0, "outcome": "merged"}),
		h.freshSnap(10, 5),
	)
	code, out, e := h.run("resume", "a1", "--note", "merge it")
	if code != 0 || !strings.HasPrefix(out, "a1 w: resume 1; it runs again") {
		t.Fatalf("resume: %d %q %q", code, out, e)
	}
	h.clock += 1800
	h.seed(append(h.logLines(), h.freshSnap(12, 5))...)
	if code, _, e := h.run("end", "a1", "100k", "--outcome", "merged"); code != 0 {
		t.Fatal(e)
	}
	log, _ := h.a.entries()
	ag := agents(log).m["a1"]
	if ag.Resumes != 1 || *ag.AgentTokens != 400000 || math.Abs(active(ag, ag.T, ag.End)-5400) > 1 {
		t.Errorf("resumes %d tokens %v ran %v", ag.Resumes, *ag.AgentTokens, active(ag, ag.T, ag.End))
	}
	if _, out, _ := h.run("log", "-n", "3"); !strings.Contains(out, "resume a1  merge it") {
		t.Errorf("log: %q", out)
	}
}

func TestResumeOneTheLimitStopped(t *testing.T) {
	h := newHarness(t)
	h.seed(
		jline(map[string]any{"t": h.clock - 3600, "kind": "start", "id": "a1", "label": "w", "model": "opus", "task": "implement"}),
		jline(map[string]any{"t": h.clock - 1800, "kind": "snap", "five": 100.0, "five_reset": h.clock - 60, "week": 5.0, "week_reset": h.clock + 86400, "scoped": map[string]any{}}),
		jline(map[string]any{"t": h.clock - 100, "kind": "start", "id": "a2", "label": "w", "model": "opus", "task": "implement"}),
		h.freshSnap(1, 5),
	)
	if code, _, e := h.run("resume", "a1"); code != 0 {
		t.Fatal(e)
	}
	log, _ := h.a.entries()
	ag := agents(log).m["a1"]
	if ag.Resumes != 1 || len(ag.Paused) != 1 || ag.Paused[0].from != h.clock-1800 || ag.Paused[0].open {
		t.Errorf("a1 %+v", ag.Paused)
	}
	if code, _, e := h.run("resume", "a2"); code != 1 || !strings.Contains(e, "a2 is running: nothing to resume") {
		t.Errorf("resume a running agent: %d %q", code, e)
	}
}

func TestNoteIsLogged(t *testing.T) {
	h := newHarness(t)
	h.seed(h.freshSnap(10, 5))
	if code, _, e := h.run("note", "merge", "conflict in layers.rs"); code != 0 {
		t.Fatal(e)
	}
	if _, out, _ := h.run("log", "-n", "1"); !strings.HasSuffix(out, "note   merge conflict in layers.rs\n") {
		t.Errorf("log: %q", out)
	}
}

func TestReviewWritesThePack(t *testing.T) {
	h := newHarness(t)
	reset := t0 + 5*3600
	h.clock = reset + 600
	lines := append(meterLog(t0, reset), jline(map[string]any{"t": t0 + 1800, "kind": "note", "note": "gate took 40 min"}))
	h.seed(lines...)
	code, out, e := h.run("review", "-n", "2")
	if code != 0 {
		t.Fatal(e)
	}
	path := strings.TrimSpace(out)
	b, err := readFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Agent workflow evidence", "## Windows", "retro   5h window", "| start | id | model:kind |", "| a2 | opus:implement | a2 |", "## Load", "- 11-03 02:10 gate took 40 min"} {
		if !strings.Contains(b, want) {
			t.Errorf("pack lacks %q:\n%s", want, b)
		}
	}
}

func TestWaitPrintsTheRetrospective(t *testing.T) {
	h := newHarness(t)
	reset := h.clock + 7200
	h.seed(h.freshSnap(60, 5))
	h.a.fetch = func(string) (*usageResp, error) {
		h.fetches++
		return usageAt(1, 5, reset+5*3600, h.clock+3*86400), nil
	}
	code, out, e := h.run("wait", "--margin", "1")
	if code != 0 {
		t.Fatal(e)
	}
	if !strings.Contains(out, "retro   5h window ") || !strings.Contains(out, "What wasted the most this window") {
		t.Errorf("wait:\n%s", out)
	}
}

func readFile(p string) (string, error) {
	b, err := os.ReadFile(p)
	return string(b), err
}

func TestPlanCountsTheMainSessionUntilTheReset(t *testing.T) {
	h := newHarness(t)
	h.seed(h.freshSnap(10, 5)) // the window resets in 2 h; a typical agent runs half an hour
	_, out, _ := h.run("plan", "sonnet:implement=2")
	if !strings.Contains(out, "(incl. ~2.0 h of the main session alongside)") {
		t.Errorf("plan:\n%s", out)
	}
}

func TestReviewIncludesTheProjectSessionLog(t *testing.T) {
	h := newHarness(t)
	reset := t0 + 5*3600
	h.clock = reset + 600
	h.seed(meterLog(t0, reset)...)
	dir := t.TempDir()
	_ = os.WriteFile(dir+"/INDEX.md", []byte("- 2026-11-03 [Gate rework](2026-11-03-gate.md)\n"), 0o644)
	_ = os.WriteFile(dir+"/2026-11-03-gate.md", []byte("## Decisions\n- one gate run per merge batch\n"), 0o644)
	h.a.sessionDir = func() string { return dir }
	_, out, _ := h.run("review")
	b, _ := readFile(strings.TrimSpace(out))
	for _, want := range []string{"## The project's session log", "[Gate rework]", "### 2026-11-03-gate.md", "one gate run per merge batch"} {
		if !strings.Contains(b, want) {
			t.Errorf("pack lacks %q", want)
		}
	}
}

func TestRetroShowsPeakLoadAgainstCores(t *testing.T) {
	h := newHarness(t)
	reset := h.clock + 600
	var lines []string
	for j := 0; j < 3; j++ {
		lines = append(lines, jline(map[string]any{"t": reset - 4*3600 + float64(j)*60, "kind": "start", "id": "r" + itoa(j), "label": "r", "model": "opus", "task": "implement"}))
	}
	for i := 0; i < 6; i++ {
		lines = append(lines, jline(map[string]any{"t": reset - 4*3600 + 300 + float64(i)*1800, "kind": "snap", "five": 10.0 * float64(i+1), "five_reset": reset, "week": 5.0, "week_reset": reset + 3*86400, "scoped": map[string]any{}, "load": 20.0 + 10*float64(i), "ncpu": 18.0}))
	}
	h.seed(lines...)
	h.clock = reset + 60
	_, out, e := h.run("retro")
	if !strings.Contains(out, "peak 3 at once on 18 cores, peak load 70 (3.9× per core)\n") {
		t.Errorf("retro:\n%s%s", out, e)
	}
}
