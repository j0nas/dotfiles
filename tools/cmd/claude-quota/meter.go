package main

// The meter: what agents cost as the 5-hour window shows it, not as their token reports say.
// An agent's notification leaves out the cached context it re-reads on every turn, which
// dominates an agent that makes hundreds of tool calls on a large context, so the token fit
// runs low. Every pair of consecutive readings of one 5-hour window is an interval: the points
// the window rose, the hours each logged agent ran in it (by model), the resumes in it and its
// length. A non-negative least-squares fit over all of them gives points per agent-hour of each
// model, points per resume, and a per-hour baseline for the main session and whatever else ran.
// `plan` prices an agent as its model's rate times the mean run of its model and kind, once a
// model has meterMinHours of evidence; until then it falls back to tokens.
//
// Each fresh reading also samples the machine's load average and cores, and which running
// agents still have a live process (one whose command line or working directory holds
// agent-<ref>, as a worktree agent's does). The retrospective (`retro`, and `wait` at every
// reset) puts a closed window's plan against its meter, with the load, resumes, stalls and
// notes beside it.

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const (
	meterMinHours = 3.0  // agent-hours of a model before plan prices it from the meter
	meterPriorW   = 0.5  // agent-hours of evidence each starting guess weighs
	resumePriorW  = 2.0  // resumes of evidence the resume guess weighs
	minRuns       = 3    // finished agents of a model and kind before their mean run is used
	loadMax       = 4.0  // load per core past which the plan warns: builds crawl, caches go cold
	stallAfter    = 1800 // seconds without a live process before status hints at a stall
	retroTop      = 2    // agents listed as costing most against their estimate
)

// Starting guesses in 5h points per agent-hour, from the meter fit over 2026-10-13..12-05
// (sonnet 4.8, opus 11.2); haiku and fable by price.
var meterPrior = map[string]float64{"haiku": 2, "sonnet": 5, "opus": 11, "fable": 11}

const resumePrior = 0.5 // 5h points a resume re-reading its transcript costs, before evidence

// Meter is the fit from the window's movement.
type Meter struct {
	Rate      map[string]float64 // 5h points per agent-hour, by model
	Hours     map[string]float64 // agent-hours of evidence, by model
	Resume    float64            // 5h points per resume
	Resumes   float64            // resumes of evidence
	Base      float64            // 5h points per hour: the main session and other use
	Intervals int
}

// share is one agent's hours in an interval.
type share struct {
	ag *Agent
	h  float64
}

// interval is the stretch between two readings of one 5-hour window.
type interval struct {
	t0, t1  float64
	dy      float64   // points the window rose
	hours   []float64 // agent-hours by model index
	resumes float64
	each    []share
	load    *float64 // per core, the higher of the two readings', if both were sampled
}

func (iv interval) dt() float64 { return (iv.t1 - iv.t0) / 3600 }

// intervals: every pair of consecutive readings of one 5-hour window, short of its limit (an
// agent the limit stopped still looks like it's running) and without a refill in between. The
// first reading of a window also makes one from the window's start, where it stood at 0.
func intervals(log []Entry) []interval {
	snaps := snapshots(log)
	var ags []*Agent
	for _, ag := range agents(log).values() {
		if modelIndex(ag.Model) >= 0 {
			ags = append(ags, ag)
		}
	}
	var resumes []float64 // when an agent (not a queued item) was resumed
	byID := agents(log).m
	for _, e := range log {
		if e.Kind == "resume" && byID[e.ID] != nil {
			resumes = append(resumes, e.T)
		}
	}
	make1 := func(t0, t1, dy float64, la, lb Entry) interval {
		iv := interval{t0: t0, t1: t1, dy: dy, hours: make([]float64, len(models))}
		for _, ag := range ags {
			if ag.T >= t1 || (ag.End != 0 && ag.End <= t0) {
				continue
			}
			if h := active(ag, t0, t1) / 3600; h > 0 {
				iv.hours[modelIndex(ag.Model)] += h
				iv.each = append(iv.each, share{ag, h})
			}
		}
		for _, r := range resumes {
			if t0 < r && r <= t1 {
				iv.resumes++
			}
		}
		if p, q := perCore(la), perCore(lb); p != nil && q != nil {
			v := max(*p, *q)
			iv.load = &v
		}
		return iv
	}
	var out []interval
	for i := 0; i+1 < len(snaps); i++ {
		a, b := snaps[i], snaps[i+1]
		if b.T <= a.T || a.Five >= 100 || b.Five >= 100 {
			continue
		}
		if sameWindow(a, b, "five") {
			if !refilled(a, b, "five") {
				out = append(out, make1(a.T, b.T, b.Five-a.Five, a, b))
			}
			continue
		}
		if b.FiveReset != nil { // b is the first reading of a new window, which began at 0
			if from := *b.FiveReset - 5*3600; from >= a.T && from < b.T && (a.FiveReset == nil || *a.FiveReset <= from+sameReset) {
				out = append(out, make1(from, b.T, b.Five, b, b))
			}
		}
	}
	return out
}

func perCore(s Entry) *float64 {
	if s.Load == nil || s.Ncpu == nil || *s.Ncpu <= 0 {
		return nil
	}
	v := *s.Load / *s.Ncpu
	return &v
}

// fitMeter: points per agent-hour by model, per resume, and per hour, over the intervals.
func fitMeter(ivs []interval) *Meter {
	k := len(models)
	var rows [][]float64
	var ys []float64
	m := &Meter{Rate: map[string]float64{}, Hours: map[string]float64{}}
	for _, iv := range ivs {
		row := make([]float64, k+2)
		copy(row, iv.hours)
		row[k], row[k+1] = iv.resumes, iv.dt()
		rows = append(rows, row)
		ys = append(ys, iv.dy)
		for i, mo := range models {
			m.Hours[mo] += iv.hours[i]
		}
		m.Resumes += iv.resumes
	}
	for i, mo := range models {
		row := make([]float64, k+2)
		row[i] = meterPriorW
		rows = append(rows, row)
		ys = append(ys, meterPrior[mo]*meterPriorW)
	}
	row := make([]float64, k+2)
	row[k] = resumePriorW
	rows, ys = append(rows, row), append(ys, resumePrior*resumePriorW)
	x := nnls(rows, ys)
	for i, mo := range models {
		m.Rate[mo] = x[i]
	}
	m.Resume, m.Base, m.Intervals = x[k], x[k+1], len(ivs)
	return m
}

// split: an interval's points, shared out as the fit predicts them and scaled to what the
// window did: to each agent, to resumes and to the baseline.
func (mt *Meter) split(iv interval) (each []float64, resumes, base float64) {
	each = make([]float64, len(iv.each))
	pred := mt.Base*iv.dt() + mt.Resume*iv.resumes
	for i, s := range iv.each {
		each[i] = mt.Rate[s.ag.Model] * s.h
		pred += each[i]
	}
	if pred <= 0 {
		return each, 0, iv.dy
	}
	f := iv.dy / pred
	for i := range each {
		each[i] *= f
	}
	return each, mt.Resume * iv.resumes * f, mt.Base * iv.dt() * f
}

// useMeter: whether the meter has seen enough of a model to price it.
func (m *Model) useMeter(model string) bool {
	return m.Meter != nil && m.Meter.Hours[model] >= meterMinHours
}

// runOf: hours a typical agent of model and kind runs: the mean (a batch's cost is the sum,
// and runs have a long tail) over its finished agents, else its model's, else everyone's.
func (m *Model) runOf(model, kind string) float64 {
	if kind == "" {
		kind = "-"
	}
	if h, ok := m.Runs[kindKey{model, kind}]; ok {
		return h
	}
	if h, ok := m.ModelRun[model]; ok {
		return h
	}
	return m.MeanRun
}

// cost: the 5h and weekly points an agent of model and kind is expected to take, and which fit
// priced it.
func (m *Model) cost(model, kind string) (five, week float64, src string) {
	ratio := 0.25
	if r := m.Rates["five"][model]; r > 0 {
		ratio = m.Rates["week"][model] / r
	}
	if m.useMeter(model) {
		five = m.Meter.Rate[model]*m.runOf(model, kind) + m.ResumesPer[model]*m.Meter.Resume
		return five, five * ratio, "meter"
	}
	size := m.sizeOf(model, kind)
	return size / 1e6 * m.Rates["five"][model], size / 1e6 * m.Rates["week"][model], "tokens"
}

// base: the per-hour baseline of window w, from the meter once it has seen meterMinHours of agents.
func (m *Model) base(w string) float64 {
	seen := 0.0
	if m.Meter != nil {
		for _, h := range m.Meter.Hours {
			seen += h
		}
	}
	if seen < meterMinHours {
		return m.Baseline[w]
	}
	if w == "week" {
		if r := m.Baseline["five"]; r > 0 {
			return m.Meter.Base * m.Baseline["week"] / r
		}
		return m.Meter.Base * 0.25
	}
	return m.Meter.Base
}

// --- the machine ---------------------------------------------------------------------------

// machineLoad: the 1-minute load average and the cores; ok false where neither can be read.
func machineLoad() (float64, float64, bool) {
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("sysctl", "-n", "vm.loadavg", "hw.ncpu").Output()
		if err != nil {
			return 0, 0, false
		}
		f := strings.Fields(strings.NewReplacer("{", " ", "}", " ").Replace(string(out)))
		if len(f) < 4 {
			return 0, 0, false
		}
		l, e1 := strconv.ParseFloat(f[0], 64)
		n, e2 := strconv.ParseFloat(f[len(f)-1], 64)
		return l, n, e1 == nil && e2 == nil
	}
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, false
	}
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0, 0, false
	}
	l, err := strconv.ParseFloat(f[0], 64)
	return l, float64(runtime.NumCPU()), err == nil
}

// liveRefs: which of refs have a process whose command line or working directory holds
// agent-<ref>, as a worktree agent's builds and shells do.
func liveRefs(refs []string) []string {
	if len(refs) == 0 {
		return nil
	}
	var text strings.Builder
	if out, err := exec.Command("ps", "-axww", "-o", "command=").Output(); err == nil {
		text.Write(out)
	}
	if out, err := exec.Command("lsof", "-d", "cwd", "-Fn").Output(); err == nil || len(out) > 0 {
		text.Write(out)
	}
	all := text.String()
	live := []string{}
	for _, r := range refs {
		if strings.Contains(all, "agent-"+r) {
			live = append(live, r)
		}
	}
	return live
}

// stalls: running agents that had a live process once and none in any reading of the last
// stallAfter seconds (at least three of them). An agent between tool calls has none either, so
// this is a hint.
func stalls(log []Entry, now float64) map[string]float64 {
	out := map[string]float64{}
	var snaps []Entry
	for _, s := range snapshots(log) {
		if s.Procs != nil {
			snaps = append(snaps, s)
		}
	}
	for _, ag := range running(log) {
		if ag.AgentRef == "" {
			continue
		}
		seen, lastSeen, quiet := false, 0.0, 0
		for _, s := range snaps {
			if s.T < ag.T {
				continue
			}
			if contains(s.Procs, ag.AgentRef) {
				seen, lastSeen, quiet = true, s.T, 0
			} else if seen {
				quiet++
			}
		}
		if seen && quiet >= 3 && now-lastSeen >= stallAfter {
			out[ag.ID] = now - lastSeen
		}
	}
	return out
}

// runningAt: how many logged agents were running at t.
func runningAt(ags []*Agent, t float64) int {
	n := 0
	for _, ag := range ags {
		if ag.T <= t && (ag.End == 0 || ag.End > t) && active(ag, t-1, t) > 0 {
			n++
		}
	}
	return n
}

// LoadFit is what the readings show of load against agents running.
type LoadFit struct {
	Ncpu     float64
	Idle     float64 // load with no agents running
	PerAgent float64 // load each running agent adds
	Readings int     // readings with agents running and the load sampled
	Hot      float64 // 5h points the meter saw per point it predicted, past loadMax per core
	HotHours float64 // agent-hours behind Hot
	Now      *Entry  // the latest reading with the load sampled
}

func fitLoad(log []Entry, ivs []interval, mt *Meter) *LoadFit {
	ags := agents(log).values()
	lf := &LoadFit{}
	var rows [][]float64
	var ys []float64
	for _, s := range snapshots(log) {
		if s.Load == nil || s.Ncpu == nil {
			continue
		}
		s := s
		lf.Now, lf.Ncpu = &s, *s.Ncpu
		n := float64(runningAt(ags, s.T))
		if n > 0 {
			lf.Readings++
		}
		rows, ys = append(rows, []float64{1, n}), append(ys, *s.Load)
	}
	if lf.Readings >= 5 {
		x := nnls(rows, ys)
		lf.Idle, lf.PerAgent = x[0], x[1]
	}
	if mt != nil {
		var got, pred float64
		for _, iv := range ivs {
			if iv.load == nil || *iv.load < loadMax {
				continue
			}
			p := mt.Base * iv.dt()
			for i, mo := range models {
				p += mt.Rate[mo] * iv.hours[i]
				lf.HotHours += iv.hours[i]
			}
			got, pred = got+iv.dy, pred+p
		}
		if pred > 0 {
			lf.Hot = got / pred
		}
	}
	return lf
}

// warnLoad: a line for plan when the agents asked for, with those running, would push the load
// past loadMax per core; "" otherwise.
func (lf *LoadFit) warnLoad(nGoing int, more float64, now float64) string {
	if lf == nil || lf.Now == nil || lf.Ncpu <= 0 || now-lf.Now.T > 3600 {
		return ""
	}
	per, how := lf.PerAgent, fmt.Sprintf("≈ %.1f per agent over %d readings", lf.PerAgent, lf.Readings)
	if per <= 0 && nGoing > 0 {
		per, how = *lf.Now.Load/float64(nGoing), fmt.Sprintf("≈ %.1f per agent now", *lf.Now.Load/float64(nGoing))
	}
	if per <= 0 {
		if *lf.Now.Load > loadMax*lf.Ncpu {
			return fmt.Sprintf("load    already %.0f on %.0f cores (%.1f× per core): start nothing heavy until it falls", *lf.Now.Load, lf.Ncpu, *lf.Now.Load/lf.Ncpu)
		}
		return ""
	}
	total := float64(nGoing) + more
	want := lf.Idle + per*total
	if want <= loadMax*lf.Ncpu {
		return ""
	}
	fit := int(math.Floor((loadMax*lf.Ncpu-lf.Idle)/per)) - nGoing
	line := fmt.Sprintf("load    %.0f agents at once would put the load near %.0f on %.0f cores (%.1f× per core; %s): start at most %d more",
		total, want, lf.Ncpu, want/lf.Ncpu, how, max(0, fit))
	if lf.Hot > 1.2 && lf.HotHours >= 2 {
		line += fmt.Sprintf(". Past %.0f× per core the meter saw %.1f× the fitted cost", loadMax, lf.Hot)
	}
	return line
}

// --- the retrospective -----------------------------------------------------------------------

// windowEnds: the reset times of the 5-hour windows the log has readings of, oldest first.
func windowEnds(log []Entry) []float64 {
	var out []float64
	for _, s := range snapshots(log) {
		if s.FiveReset == nil {
			continue
		}
		if n := len(out); n == 0 || abs(out[n-1]-*s.FiveReset) >= sameReset {
			out = append(out, *s.FiveReset)
		}
	}
	return out
}

// windowAt: the end of the window holding t; else the last window closed by t.
func windowAt(log []Entry, t float64) (float64, bool) {
	var last float64
	found := false
	for _, end := range windowEnds(log) {
		if end-5*3600 <= t && t < end {
			return end, true
		}
		if end <= t {
			last, found = end, true
		}
	}
	return last, found
}

// agentRow is one agent's part in a window, for the retrospective and the review.
type agentRow struct {
	ag      *Agent
	est     float64 // what it was priced at
	logged  bool    // est was logged at its start (else priced now from tokens, as plan did)
	cost    float64 // its share of the meter over its whole run
	inWin   float64 // its share within the window
	ran     float64 // hours it ran
	typical float64 // median run of its model and kind
}

type retroData struct {
	from, to         float64
	snaps            []Entry
	used, week0      float64
	week1            float64
	started, ended   int
	resumed, resumes int
	peak             int
	peakLoad         *float64
	peakRun          int // agents running at the reading of peak load
	ncpu             float64
	planned          float64
	agentPts, other  float64
	resumePts        float64
	rows             []agentRow
	notes            []Entry
	stopped          int // agents running when the window reached its limit
	stalled          map[string]float64
}

// medianRuns: the median run in hours by model and kind, over finished agents.
func medianRuns(ags []*Agent) map[kindKey]float64 {
	by := map[kindKey][]float64{}
	for _, ag := range ags {
		if ag.End != 0 {
			k := kindKey{ag.Model, ag.task()}
			by[k] = append(by[k], active(ag, ag.T, ag.End)/3600)
		}
	}
	out := map[kindKey]float64{}
	for k, v := range by {
		out[k] = median(v)
	}
	return out
}

func gatherRetro(log []Entry, end float64, m *Model, ivs []interval) *retroData {
	r := &retroData{from: end - 5*3600, to: end, stalled: map[string]float64{}}
	for _, s := range snapshots(log) {
		if s.FiveReset != nil && abs(*s.FiveReset-end) < sameReset {
			r.snaps = append(r.snaps, s)
		}
	}
	if len(r.snaps) == 0 {
		return r
	}
	r.used = r.snaps[0].Five
	for i := 0; i+1 < len(r.snaps); i++ {
		a, b := r.snaps[i], r.snaps[i+1]
		r.used += max(0, b.Five-a.Five)
	}
	r.week0, r.week1 = r.snaps[0].Week, r.snaps[len(r.snaps)-1].Week
	if r.ncpu == 0 { // cores from any reading, for peak concurrency against them
		for _, s := range snapshots(log) {
			if s.Ncpu != nil {
				r.ncpu = *s.Ncpu
			}
		}
	}
	all := agents(log).values()
	for _, s := range r.snaps {
		if p := perCore(s); p != nil && (r.peakLoad == nil || *s.Load > *r.peakLoad) {
			v := *s.Load
			r.peakLoad, r.ncpu, r.peakRun = &v, *s.Ncpu, runningAt(all, s.T)
		}
	}
	typical := medianRuns(all)
	starts := map[string]*float64{}
	for _, e := range log {
		if e.Kind == "start" {
			starts[e.ID] = e.Est
		}
	}
	// each agent's share of the meter, over its whole run and within the window
	cost, inWin := map[string]float64{}, map[string]float64{}
	for _, iv := range ivs {
		if iv.t1 <= r.from-24*3600 || iv.t0 >= r.to+24*3600 {
			continue
		}
		each, res, base := m.Meter.split(iv)
		in := iv.t0 >= r.from-1 && iv.t1 <= r.to+1
		for i, s := range iv.each {
			cost[s.ag.ID] += each[i]
			if in {
				inWin[s.ag.ID] += each[i]
			}
		}
		if in {
			r.other += base
			r.resumePts += res
		}
	}
	for _, ag := range all {
		if ag.T >= r.to || (ag.End != 0 && ag.End <= r.from) || active(ag, r.from, r.to) <= 0 {
			continue
		}
		row := agentRow{ag: ag, cost: cost[ag.ID], inWin: inWin[ag.ID], typical: typical[kindKey{ag.Model, ag.task()}]}
		end := ag.End
		if end == 0 {
			end = r.to
		}
		row.ran = active(ag, ag.T, end) / 3600
		if e := starts[ag.ID]; e != nil {
			row.est, row.logged = *e, true
		} else {
			size := m.sizeOf(ag.Model, taskOf(ag))
			row.est = size / 1e6 * m.Rates["five"][ag.Model]
		}
		if ag.T >= r.from {
			r.started++
		}
		if row.ran > 0 { // its price, for the share of its run that fell in this window
			r.planned += row.est * min(1, active(ag, r.from, r.to)/3600/row.ran)
		}
		if ag.End != 0 && ag.End < r.to {
			r.ended++
		}
		r.agentPts += row.inWin
		r.rows = append(r.rows, row)
	}
	byID := map[string]bool{}
	for _, ag := range all {
		byID[ag.ID] = true
	}
	for _, e := range log {
		switch {
		case e.T < r.from || e.T >= r.to:
		case e.Kind == "resume" && byID[e.ID]:
			r.resumes++
		case e.Kind == "note":
			r.notes = append(r.notes, e)
		}
	}
	resumedIDs := map[string]bool{}
	for _, e := range log {
		if e.Kind == "resume" && e.T >= r.from && e.T < r.to {
			for _, row := range r.rows {
				if row.ag.ID == e.ID {
					resumedIDs[e.ID] = true
				}
			}
		}
	}
	r.resumed = len(resumedIDs)
	for _, s := range r.snaps { // the agents running when the window first reached its limit
		if s.Five >= 100 {
			r.stopped = runningAt(all, s.T)
			break
		}
	}
	for t := r.from; t < r.to; t += 60 {
		r.peak = max(r.peak, runningAt(all, t))
	}
	// stall hints: an agent quiet for stallAfter while logged running in the window
	var probed []Entry
	for _, s := range r.snaps {
		if s.Procs != nil {
			probed = append(probed, s)
		}
	}
	for _, row := range r.rows {
		ref := row.ag.AgentRef
		if ref == "" {
			continue
		}
		seen, last, longest := false, 0.0, 0.0
		for _, s := range probed {
			if active(row.ag, s.T-1, s.T) <= 0 {
				continue
			}
			if contains(s.Procs, ref) {
				seen, last = true, s.T
			} else if seen {
				longest = max(longest, s.T-last)
			}
		}
		if longest >= stallAfter {
			r.stalled[row.ag.ID] = longest
		}
	}
	return r
}

// retro: the block for the window ending at end, about ten lines.
func (a *app) retro(log []Entry, end float64) []string {
	m := learn(log)
	r := gatherRetro(log, end, m, m.ivs)
	day := at(r.from).Format("Jan 02")
	head := fmt.Sprintf("retro   5h window %s–%s %s", atClock(r.from), atClock(r.to), day)
	if len(r.snaps) == 0 {
		return []string{head + ": no readings"}
	}
	var out []string
	out = append(out, fmt.Sprintf("%s: used %.0f pts (week %.0f→%.0f%%)", head, r.used, r.week0, r.week1))
	how := "as priced at their start"
	for _, row := range r.rows {
		if !row.logged {
			how = "re-priced from tokens, as plan then did"
			break
		}
	}
	plan := fmt.Sprintf("plan    the agents' time here was priced at %.0f pts (%s); the meter says they took ~%.0f", r.planned, how, r.agentPts)
	if r.planned > 0 {
		plan += fmt.Sprintf(" (%.1f×)", r.agentPts/r.planned)
	}
	plan += fmt.Sprintf("; main session and other use ~%.0f", r.other)
	if r.resumePts >= 1 {
		plan += fmt.Sprintf(", resumes ~%.0f", r.resumePts)
	}
	out = append(out, plan)
	ag := fmt.Sprintf("agents  %d ran: %d started, %d finished, %d resumed", len(r.rows), r.started, r.ended, r.resumed)
	if r.resumes > r.resumed {
		ag += " (" + plural(r.resumes, "resume") + ")"
	}
	ag += fmt.Sprintf("; peak %d at once", r.peak)
	switch {
	case r.peakLoad != nil:
		ag += fmt.Sprintf(" on %.0f cores, peak load %.0f (%.1f× per core)", r.ncpu, *r.peakLoad, *r.peakLoad/r.ncpu)
	case r.ncpu > 0:
		ag += fmt.Sprintf(" on %.0f cores, load not sampled", r.ncpu)
	default:
		ag += ", load not sampled"
	}
	out = append(out, ag)
	rows := append([]agentRow(nil), r.rows...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].cost-rows[i].est > rows[j].cost-rows[j].est })
	for i, row := range rows {
		if i >= retroTop || row.cost <= row.est {
			break
		}
		lead := "costly"
		if i > 0 {
			lead = "      "
		}
		line := fmt.Sprintf("%s  %s %s:%s %q ~%.0f pts vs %.0f priced", lead, row.ag.ID, row.ag.Model, row.ag.task(), clip(row.ag.Label, 40), row.cost, row.est)
		if row.typical > 0 {
			line += fmt.Sprintf(", ran %s vs %s median", hours(row.ran*3600), hours(row.typical*3600))
		}
		if row.ag.Resumes > 0 {
			line += ", " + plural(row.ag.Resumes, "resume")
		}
		out = append(out, line)
	}
	if len(r.stalled) > 0 {
		var parts []string
		for _, row := range r.rows {
			if d, ok := r.stalled[row.ag.ID]; ok {
				parts = append(parts, fmt.Sprintf("%s (%s)", row.ag.ID, hours(d)))
			}
		}
		out = append(out, "stalls  no live process for a stretch while logged running: "+strings.Join(parts, ", "))
	}
	if len(r.notes) > 0 {
		var parts []string
		for _, n := range r.notes {
			parts = append(parts, atClock(n.T)+" "+clip(str(n.Note), 60))
		}
		if len(parts) > 3 {
			parts = append(parts[:3], fmt.Sprintf("+%d more (`claude-quota log`)", len(parts)-3))
		}
		out = append(out, "notes   "+strings.Join(parts, "; "))
	}
	for _, s := range suggest(r) {
		out = append(out, "try     "+s)
	}
	out = append(out, "What wasted the most this window, and what one change goes in before the next batch?")
	return out
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// suggest: up to two concrete changes, the costliest first, from what the window shows.
func suggest(r *retroData) []string {
	type idea struct {
		weight float64
		text   string
	}
	var ideas []idea
	over := 0.0
	if r.planned > 0 {
		over = r.agentPts / r.planned
	}
	if over >= 1.5 && r.peak >= 3 {
		k := int(math.Ceil(float64(r.peak) * 2 / 3))
		at := ""
		if r.peakLoad != nil && r.ncpu > 0 && r.peakRun >= 2 && 2*r.peakRun >= r.peak { // load read while most of them ran
			per := *r.peakLoad / float64(r.peakRun)
			k = int(math.Floor(loadMax * r.ncpu / per))
			at = fmt.Sprintf(" at load %.0f", *r.peakLoad)
		}
		k = min(max(k, 1), r.peak-1)
		ideas = append(ideas, idea{r.agentPts - r.planned, fmt.Sprintf("%d agents%s overran %.1f×: start at most %d", r.peak, at, over, k)})
	} else if over >= 1.5 {
		ideas = append(ideas, idea{r.agentPts - r.planned, fmt.Sprintf("the agents overran their price %.1f×: plan from the meter (`claude-quota learn`), not from tokens", over)})
	}
	slow := 0
	for _, row := range r.rows {
		if row.typical > 0 && row.ran > 2*row.typical && row.ran > 0.5 {
			slow++
		}
	}
	if slow > 0 {
		ideas = append(ideas, idea{float64(slow) * 5, fmt.Sprintf("%d agents ran over twice their kind's median: look at what they waited on (builds, the gate script) before the next batch", slow)})
	}
	if r.resumes >= 2 {
		ideas = append(ideas, idea{max(r.resumePts, float64(r.resumes)), fmt.Sprintf("%d resumes re-read their transcripts: brief a fresh small agent for a merge or fix instead", r.resumes)})
	}
	if r.used > 0 && r.other >= 0.25*r.used && r.other >= 10 {
		ideas = append(ideas, idea{r.other, fmt.Sprintf("the main session and other use took ~%.0f pts (%.0f%%): compact at breaks, fewer polling turns", r.other, 100*r.other/r.used)})
	}
	if r.stopped > 0 {
		ideas = append(ideas, idea{10 * float64(r.stopped), fmt.Sprintf("the limit stopped %s mid-task: start only what `plan` says fits before the reset, queue the rest", plural(r.stopped, "agent"))})
	}
	if len(r.stalled) > 0 {
		ideas = append(ideas, idea{float64(len(r.stalled)) * 5, fmt.Sprintf("%d agents sat with no live process: check on an agent that says it's waiting on background work", len(r.stalled))})
	}
	sort.SliceStable(ideas, func(i, j int) bool { return ideas[i].weight > ideas[j].weight })
	var out []string
	for i := 0; i < len(ideas) && i < 2; i++ {
		out = append(out, ideas[i].text)
	}
	return out
}

// --- the review pack -------------------------------------------------------------------------

// review writes the evidence for an outside reviewer: the last n windows' retrospectives, every
// agent in them, the load readings, the notes and the project's session log.
func (a *app) review(log []Entry, n int, outPath string) (string, error) {
	m := learn(log)
	now := a.time()
	var ends []float64
	for _, e := range windowEnds(log) {
		if e <= now+5*3600 {
			ends = append(ends, e)
		}
	}
	if len(ends) > n {
		ends = ends[len(ends)-n:]
	}
	var b strings.Builder
	b.WriteString("# Agent workflow evidence\n\n")
	b.WriteString("Readings of a Claude account's usage limits and the agents a session ran, logged by `claude-quota`. ")
	b.WriteString("The 5-hour window is a usage limit that fills from 0 to 100% and resets five hours after its first use; agents running when it fills are stopped. ")
	b.WriteString("Points are percent of that window. An agent's cost here is its share of the window's movement, split by a least-squares fit over all readings.\n\n")
	if len(ends) == 0 {
		b.WriteString("No windows with readings.\n")
	}
	from := now
	if len(ends) > 0 {
		from = ends[0] - 5*3600
	}
	b.WriteString("## Windows\n\n")
	for _, e := range ends {
		b.WriteString("```\n")
		for _, l := range a.retro(log, e) {
			b.WriteString(l + "\n")
		}
		b.WriteString("```\n\n")
	}
	b.WriteString("## Agents\n\nOne row per agent that ran in these windows. `priced` is the estimate (5h points) at its start; `cost` its share of the meter over its whole run; `median` the median run of its model and kind.\n\n")
	b.WriteString("| start | id | model:kind | label | ran | median | tokens | resumes | outcome | priced | cost |\n|---|---|---|---|---|---|---|---|---|---|---|\n")
	seen := map[string]bool{}
	for _, e := range ends {
		r := gatherRetro(log, e, m, m.ivs)
		for _, row := range r.rows {
			if seen[row.ag.ID] {
				continue
			}
			seen[row.ag.ID] = true
			tok := "-"
			if row.ag.AgentTokens != nil {
				tok = fmt.Sprintf("%.0fk", *row.ag.AgentTokens/1e3)
			}
			oc := str(row.ag.AgentOutcome)
			if row.ag.End == 0 {
				oc = "running"
			}
			fmt.Fprintf(&b, "| %s | %s | %s:%s | %s | %s | %s | %s | %d | %s | %.1f | %.1f |\n",
				at(row.ag.T).Format("01-02 15:04"), row.ag.ID, row.ag.Model, row.ag.task(), strings.ReplaceAll(row.ag.Label, "|", "/"),
				hours(row.ran*3600), hours(row.typical*3600), tok, row.ag.Resumes, oc, row.est, row.cost)
		}
	}
	b.WriteString("\n## Load\n\nReadings with the machine's load sampled (1-minute load average), with the agents logged running at each.\n\n| time | 5h % | load | cores | agents running | agents with a live process |\n|---|---|---|---|---|---|\n")
	all := agents(log).values()
	lastRow := 0.0
	for _, s := range snapshots(log) {
		if s.T < from || s.Load == nil || s.Ncpu == nil || s.T-lastRow < 600 {
			continue
		}
		lastRow = s.T
		live := "-"
		if s.Procs != nil {
			live = strconv.Itoa(len(s.Procs))
		}
		fmt.Fprintf(&b, "| %s | %.0f | %.1f | %.0f | %d | %s |\n", at(s.T).Format("01-02 15:04"), s.Five, *s.Load, *s.Ncpu, runningAt(all, s.T), live)
	}
	b.WriteString("\n## Notes logged by the session\n\n")
	for _, e := range log {
		if e.Kind == "note" && e.T >= from {
			fmt.Fprintf(&b, "- %s %s\n", at(e.T).Format("01-02 15:04"), str(e.Note))
		}
	}
	dir := ""
	if a.sessionDir != nil {
		dir = a.sessionDir()
	}
	if dir != "" {
		b.WriteString("\n## The project's session log\n\nFrom `" + dir + "`: the index, then the session files changed in this span.\n\n")
		if idx, err := os.ReadFile(filepath.Join(dir, "INDEX.md")); err == nil {
			b.WriteString(clipBytes(string(idx), 8000) + "\n")
		}
		files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		sort.Strings(files)
		budget := 40000
		for _, f := range files {
			st, err := os.Stat(f)
			if err != nil || filepath.Base(f) == "INDEX.md" || float64(st.ModTime().Unix()) < from || budget <= 0 {
				continue
			}
			body, _ := os.ReadFile(f)
			text := clipBytes(string(body), budget)
			budget -= len(text)
			b.WriteString("\n### " + filepath.Base(f) + "\n\n" + text + "\n")
		}
	}
	if outPath == "" {
		outPath = filepath.Join(a.stateDir(), "review-"+at(now).Format("2006-01-02-1504")+".md")
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", err
	}
	return outPath, os.WriteFile(outPath, []byte(b.String()), 0o644)
}

func clipBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n…(cut)\n"
}

// sessionLogDir: the current project's llm-sessions folder, as `llm-log path` prints it.
func sessionLogDir() string {
	out, err := exec.Command("llm-log", "path").Output()
	if err != nil {
		return ""
	}
	dir := strings.TrimSpace(string(out))
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	return dir
}
