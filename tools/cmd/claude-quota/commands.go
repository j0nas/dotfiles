package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func (a *app) cmdStart(p *parsed) error {
	model, err := modelOf(*p.str("model"))
	if err != nil {
		return err
	}
	if _, err := a.snapshot(fresh); err != nil {
		return err
	}
	id := a.newID("a")
	var task any
	if k := p.str("kind"); k != nil {
		task = *k
	}
	e := map[string]any{"t": a.time(), "kind": "start", "id": id, "label": *p.str("label"), "model": model, "task": task}
	if log, err := a.entries(); err == nil { // what plan would price it at, for the retrospective
		five, _, _ := learn(log).cost(model, str(p.str("kind")))
		e["est"] = math.Round(five*10) / 10
	}
	if r := p.str("ref"); r != nil {
		e["ref"] = *r
	}
	if err := a.appendEntry(e); err != nil {
		return err
	}
	a.println(id)
	return nil
}

func (a *app) cmdEnd(p *parsed) error {
	outcome := p.str("outcome")
	if outcome != nil && *outcome != "" && !contains(outcomes, *outcome) {
		return die("outcome must be one of ('merged', 'fixed', 'partial', 'discarded')")
	}
	tokens, err := amount(*p.str("tokens"))
	if err != nil {
		return err
	}
	s, err := a.snapshot(fresh)
	if err != nil {
		return err
	}
	id := *p.str("id")
	var oc any
	if outcome != nil {
		oc = *outcome
	}
	if err := a.appendEntry(map[string]any{"t": a.time(), "kind": "end", "id": id, "tokens": tokens, "outcome": oc}); err != nil {
		return err
	}
	log, err := a.entries()
	if err != nil {
		return err
	}
	if ag := agents(log).m[id]; ag != nil {
		a.printf("%s %s: ran %s, %.0fk tokens\n", id, ag.Label, hours(active(ag, ag.T, s.T)), tokens/1e3)
	}
	return nil
}

func (a *app) cmdLearn() error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	m := learn(log)
	src := "fitted directly"
	if m.Derived {
		src = "from the 5h rates × the week/5h ratio"
	}
	a.printf("%d finished agents. %% of each window per Mtok (week %s; priors weigh %.1f Mtok):\n", m.Agents, src, priorWeight)
	for _, mo := range models {
		a.printf("  %-7s week %5.2f   5h %5.2f   typical agent %4.0fk   (logged %.1f Mtok)\n",
			mo, m.Rates["week"][mo], m.Rates["five"][mo], m.ModelSize[mo]/1e3, m.Evidence[mo])
	}
	a.printf("  baseline (main session and other use): week %.2f %%/h, 5h %.2f %%/h\n", m.Baseline["week"], m.Baseline["five"])
	a.printf("  an agent's median run: %.0f min\n", m.RunHours*60)
	mt := m.Meter
	a.printf("meter: 5h points per agent-hour, from %d intervals between readings (plan uses it past %.0f agent-hours):\n", mt.Intervals, meterMinHours)
	for _, mo := range models {
		use := "tokens"
		if m.useMeter(mo) {
			use = "meter"
		}
		five, _, _ := m.cost(mo, "")
		a.printf("  %-7s %5.1f pts/h   seen %6.1f agent-h   mean run %3.0f min   resumes/agent %.2f   → %4.1f pts an agent (%s)\n",
			mo, mt.Rate[mo], mt.Hours[mo], m.runOf(mo, "")*60, m.ResumesPer[mo], five, use)
	}
	a.printf("  baseline (main session and other use) %.1f pts/h; a resume %.1f pts (%.0f seen)\n", mt.Base, mt.Resume, mt.Resumes)
	if lf := m.Load; lf != nil && lf.Ncpu > 0 {
		line := fmt.Sprintf("  load: %d readings with agents running on %.0f cores", lf.Readings, lf.Ncpu)
		if lf.PerAgent > 0 {
			line += fmt.Sprintf("; %.1f idle + %.1f per agent", lf.Idle, lf.PerAgent)
		}
		if lf.HotHours > 0 {
			line += fmt.Sprintf("; past %.0f× per core the meter saw %.2f× the fitted cost (%.1f agent-h)", loadMax, lf.Hot, lf.HotHours)
		}
		a.println(line)
	}
	if len(m.Sizes) > 0 {
		a.println("by model and kind: median tokens, mean run, outcomes (merged/fixed/partial/discarded)")
		keys := make([]kindKey, 0, len(m.Sizes))
		for k := range m.Sizes {
			keys = append(keys, k)
		}
		sortKinds(keys)
		for _, k := range keys {
			tally := "-"
			if o, ok := m.Outcomes[k]; ok {
				parts := make([]string, len(outcomes))
				for i, x := range outcomes {
					parts[i] = strconv.Itoa(o[x])
				}
				tally = strings.Join(parts, "/")
			}
			run := "   -"
			if h, ok := m.Runs[k]; ok {
				run = fmt.Sprintf("%3.0fm", h*60)
			}
			a.printf("  %s:%s %5.0fk  %s   %s\n", k.model, padTo(k.kind, 12), m.Sizes[k]/1e3, run, tally)
		}
	}
	return nil
}

// padTo pads like Python's {s:12}: to a width counted in characters.
func padTo(s string, w int) string {
	if n := len([]rune(s)); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func (a *app) cmdPlan(p *parsed) error {
	type want struct {
		model, kind string
		n           float64
	}
	var wants []want
	for _, item := range p.vals["agents"] {
		spec, n, _ := strings.Cut(item, "=")
		model, kind, _ := strings.Cut(spec, ":")
		mo, err := modelOf(model)
		if err != nil {
			return err
		}
		cnt := 1.0
		if n != "" {
			f, ok := pyFloat(n)
			if !ok {
				return die("can't read %s as a count", pyRepr(n))
			}
			cnt = f
		}
		wants = append(wants, want{mo, kind, cnt})
	}
	override := map[string]float64{}
	for _, x := range p.vals["size"] {
		k, v, _ := strings.Cut(x, "=")
		mo, err := modelOf(k)
		if err != nil {
			return err
		}
		f, err := amount(v)
		if err != nil {
			return err
		}
		override[mo] = f
	}
	s, err := a.snapshot(fresh)
	if err != nil {
		return err
	}
	log, err := a.entries()
	if err != nil {
		return err
	}
	m := learn(log)
	pc := a.pace(log)
	target := p.float("target", pc.target)
	cost := map[string]float64{"week": 0, "five": 0}
	count := 0.0
	srcs := map[string]bool{}
	longest, sum := 0.0, 0.0 // hours: the longest typical run asked for, and all of them
	for _, w := range wants {
		five, week, src := m.cost(w.model, w.kind)
		if size := override[w.model]; size != 0 {
			five, week, src = size/1e6*m.Rates["five"][w.model], size/1e6*m.Rates["week"][w.model], "tokens"
		}
		srcs[src] = true
		cost["five"] += w.n * five
		cost["week"] += w.n * week
		count += w.n
		longest = max(longest, m.runOf(w.model, w.kind))
		sum += w.n * m.runOf(w.model, w.kind)
	}
	// The main session (and anything else) keeps spending while the agents run: a parallel
	// batch lasts about its longest run, a serial one the sum. A session that runs agents stays
	// up to watch them, at least until the 5-hour window resets (an overnight run spent ~3 pts
	// an hour that way), so it's counted until then at least.
	hoursRunning := longest
	if p.flag("serial") {
		hoursRunning = sum
	}
	hoursRunning = max(hoursRunning, (*s.FiveReset-s.T)/3600)
	if count == 0 {
		hoursRunning = 0
	}
	for _, win := range []string{"week", "five"} {
		cost[win] += m.base(win) * hoursRunning
	}
	now := s.T
	// The agents already running keep spending too: what's left is what they leave.
	going, nGoing := m.inFlight(log, now)
	// Each unredeemed reset is a full window more. One that refills both counts for the week
	// only: it's worth most redeemed once the week is spent, not to widen the 5-hour window at hand.
	extra := map[string]float64{"week": 0, "five": 0}
	for _, r := range liveResets(log, now) {
		if r.Window == "five" {
			extra["five"] += 100
		} else {
			extra["week"] += 100
		}
	}
	weekLeft := target - s.Week + extra["week"] - going["week"]
	fiveLeft := max(0, pc.fiveCap-s.Five+extra["five"]-going["five"])
	if err := a.showStatus(s, target); err != nil {
		return err
	}
	a.println("")
	if nGoing > 0 {
		pl := ""
		if nGoing > 1 {
			pl = "s"
		}
		a.printf("running %d agent%s still going ≈ %.0f pts more of this 5h window, %.1f of the week: counted as spent below\n", nGoing, pl, going["five"], going["week"])
	}
	items := make([]string, len(wants))
	for i, w := range wants {
		k := ""
		if w.kind != "" {
			k = ":" + w.kind
		}
		items[i] = fmt.Sprintf("%s%s×%.6g", w.model, k, w.n)
	}
	how := "priced from the meter: 5h points per agent-hour × the mean run of each model and kind"
	switch {
	case srcs["meter"] && srcs["tokens"]:
		how = "priced from the meter where a model has the evidence, else from tokens"
	case srcs["tokens"]:
		how = "priced from tokens: the meter hasn't seen enough of these models yet"
	}
	a.printf("to run  %s  ≈ %.1f pts of the week, %.0f pts of a 5h window (incl. ~%.1f h of the main session alongside)\n        %s\n",
		strings.Join(items, ", "), cost["week"], cost["five"], hoursRunning, how)
	if line := m.Load.warnLoad(nGoing, count, now); line != "" {
		a.println(line)
	}
	if cost["week"] > weekLeft {
		a.printf("week    short by %.1f pts: move agents down a model (opus→sonnet→haiku) first, then drop the least valuable items.\n", cost["week"]-weekLeft)
	} else {
		spare := weekLeft - cost["week"]
		a.printf("week    fits with %.1f pts to spare; the week doesn't limit this. Don't pad the work.\n", spare)
		if extra["week"] != 0 {
			a.println("        That counts the unredeemed limit reset: spend the week toward its limit before it expires, then redeem it.")
		}
		switch {
		case pc.sprint != nil && spare > 15:
			a.println("        A sprint with a large spare: put it into quality (a stronger model, a review pass).")
		case *s.WeekReset-now < 24*3600 && spare > 15:
			a.println("        The reset is close and the spare is large: put it into quality (a stronger model, a review pass).")
		}
	}
	if cost["five"] <= fiveLeft {
		a.printf("5h      fits in this window (%.0f pts left, resets in %s): run it in parallel.\n", fiveLeft, hours(*s.FiveReset-now))
	} else {
		each := 0.0
		if count != 0 {
			each = cost["five"] / count
		}
		fit := 0
		if each != 0 {
			fit = int(math.Floor(fiveLeft / each))
		}
		a.printf("5h      about %d of %.6g fit in this window (~%.1f pts each, %.0f left); queue the rest for the reset in %s (`claude-quota queue add`, then `claude-quota wait` in the background).\n",
			fit, count, each, fiveLeft, hours(*s.FiveReset-now))
	}
	switch {
	case count == 0:
	case pc.sprint != nil:
		a.println("        Sprint: start only what fits before the reset and queue the rest: an agent the limit stops re-reads its whole transcript when resumed. Running agents aren't suspended. Keep `claude-quota wait` going in the background while agents run: it wakes the session at the reset with the queue and any agent the limit stopped.")
	default:
		a.println("        While agents run, keep `claude-quota watch` going in the background: it exits in time to pause them before the window's limit stops them.")
	}
	return nil
}

// reading takes a snapshot and then the verdict on it from the log as it stands after, at the
// thresholds given, else those in force.
func (a *app) reading(p *parsed) (Entry, string, string, error) {
	s, err := a.snapshot(fresh)
	if err != nil {
		return s, "", "", err
	}
	log, err := a.entries()
	if err != nil {
		return s, "", "", err
	}
	pc := a.pace(log)
	state, why := learn(log).verdict(log, s, p.float("at", pc.at), p.float("lead", pc.lead))
	return s, state, why, nil
}

func (a *app) cmdGuard(p *parsed) error {
	s, state, why, err := a.reading(p)
	if err != nil {
		return err
	}
	a.printf("%s: %s\n", state, why)
	if state != "ok" {
		a.println(advise(state, s))
	}
	return nil
}

// cmdWatch reads the usage every few minutes while agents run, and exits (waking the session
// that started it in the background) once they should be paused, or once none are running.
func (a *app) cmdWatch(p *parsed) error {
	every := p.float("every", watchEvery)
	for {
		s, state, why, err := a.reading(p)
		if err != nil {
			return err
		}
		if state != "ok" {
			a.printf("%s (%s): %s\n%s\n", state, atClock(s.T), why, advise(state, s))
			return nil
		}
		log, err := a.entries()
		if err != nil {
			return err
		}
		if len(running(log)) == 0 {
			a.printf("no agents running (%s): watch ends. %s\n", atClock(s.T), why)
			return nil
		}
		a.sleep(time.Duration(every * float64(time.Second)))
	}
}

func (a *app) cmdSuspend(p *parsed) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	id := *p.str("id")
	ag := agents(log).m[id]
	if ag == nil || ag.End != 0 {
		return die("no open agent %s; `claude-quota status` lists them", pyRepr(id))
	}
	if suspended(ag) {
		return die("%s is already suspended", id)
	}
	return a.appendEntry(map[string]any{"t": a.time(), "kind": "suspend", "id": id, "ref": nullable(p.str("ref")), "note": nullable(p.str("note"))})
}

func nullable(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func (a *app) cmdQueueAdd(p *parsed) error {
	model, kind, _ := strings.Cut(*p.str("spec"), ":")
	mo, err := modelOf(model)
	if err != nil {
		return err
	}
	var task any
	if kind != "" {
		task = kind
	}
	id := a.newID("q")
	if err := a.appendEntry(map[string]any{"t": a.time(), "kind": "queue", "id": id, "label": *p.str("label"), "model": mo, "task": task, "note": nullable(p.str("note"))}); err != nil {
		return err
	}
	a.println(id)
	return nil
}

func (a *app) cmdQueueDrop(p *parsed) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	id := *p.str("id")
	found := false
	for _, q := range queued(log) {
		found = found || q.ID == id
	}
	if !found {
		return die("nothing queued as %s; `claude-quota queue` lists it", pyRepr(id))
	}
	return a.appendEntry(map[string]any{"t": a.time(), "kind": "drop", "id": id})
}

func (a *app) cmdQueueList() error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	for _, q := range queued(log) {
		line := fmt.Sprintf("%s  %s:%s  %s", q.ID, q.Model, q.task(), q.Label)
		if n := str(q.Note); n != "" {
			line += "  — " + n
		}
		a.println(line)
	}
	return nil
}

// handOut lists the suspended agents, the agents a limit stopped and the queued work, and (unless
// dry) logs them handed out: a suspended agent runs again from now, a stopped one is logged
// suspended from the reading that caught the limit, and a queued item is started with `start`
// as any agent is.
func (a *app) handOut(dry bool) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	pc := a.pace(log)
	type stop struct {
		ag  *Agent
		t   float64
		why string
	}
	var paused []*Agent
	var stopped []stop
	snaps := snapshots(log)
	for _, ag := range agents(log).values() {
		if suspended(ag) {
			paused = append(paused, ag)
		} else if ag.End == 0 {
			if t, why, ok := stoppedAt(ag, snaps); ok {
				stopped = append(stopped, stop{ag, t, why})
			}
		}
	}
	waiting := queued(log)
	if len(paused) == 0 && len(stopped) == 0 && len(waiting) == 0 {
		a.println("nothing suspended or queued")
		if pc.sprint != nil && len(running(log)) > 0 {
			a.println("Sprint: agents are still running: run `claude-quota wait` in the background again, for the next reset.")
		}
		return nil
	}
	resume := func(ag *Agent, note string) {
		to := " → resume it"
		if ag.AgentRef != "" {
			to = " → resume it (SendMessage " + ag.AgentRef + ")"
		}
		line := fmt.Sprintf("resume %s  %s:%s  %s%s", ag.ID, ag.Model, ag.task(), ag.Label, to)
		if note != "" {
			line += ": " + note
		}
		a.println(line)
	}
	for _, ag := range paused {
		resume(ag, str(ag.AgentNote))
	}
	for _, st := range stopped {
		resume(st.ag, "stopped by "+st.why+" at "+atClock(st.t))
	}
	for _, q := range waiting {
		line := fmt.Sprintf("start  %s  %s:%s  %s → `claude-quota start` it", q.ID, q.Model, q.task(), q.Label)
		if n := str(q.Note); n != "" {
			line += ": " + n
		}
		a.println(line)
	}
	switch {
	case pc.sprint != nil:
		a.println("Sprint: start the queued work (`claude-quota plan` shows what fits this window), and run `claude-quota wait` in the background again while agents run: it wakes the session at the next reset with whatever the limit stops.")
	case len(waiting) > 0:
		a.println("Price the queued work with `claude-quota plan` first, leaving room for the session itself, and keep `claude-quota watch` going in the background while it runs.")
	}
	if dry {
		return nil
	}
	var ids []string
	for _, ag := range paused {
		ids = append(ids, ag.ID)
	}
	for _, st := range stopped {
		if err := a.appendEntry(map[string]any{"t": st.t, "kind": "suspend", "id": st.ag.ID, "ref": nil, "note": "stopped by " + st.why}); err != nil {
			return err
		}
		ids = append(ids, st.ag.ID)
	}
	for _, q := range waiting {
		ids = append(ids, q.ID)
	}
	if len(waiting) > 0 {
		a.println("Handing out empties the queue: `claude-quota queue add` again whatever you don't start now.")
	}
	for _, id := range ids {
		if err := a.appendEntry(map[string]any{"t": a.time(), "kind": "resume", "id": id}); err != nil {
			return err
		}
	}
	return nil
}

func seconds(f float64) time.Duration { return time.Duration(max(0, f) * float64(time.Second)) }

// cmdWait sleeps until the account can run again, then hands out what's suspended, stopped by a
// limit, and queued. Run in the background, its exit wakes the session. It sleeps to the 5-hour
// window's reset, taking a reading every so often while agents run: that puts the moment the
// limit stops them on record, and a week spent with a limit reset still open ends the wait at
// once, since only the user can redeem it. A spent week is waited out: until a reset is redeemed,
// or else until the week resets.
func (a *app) cmdWait(p *parsed) error {
	every := max(60, p.float("every", waitEvery))
	margin := p.float("margin", waitMargin) * 60
	s, err := a.snapshot(fresh)
	if err != nil {
		return err
	}
	if s.Week >= 100 {
		n, err := a.waitWeek(s, every, margin)
		if err != nil {
			return err
		}
		if n.Five < 100 {
			return a.wake(n)
		}
		s = n
	}
	target := *s.FiveReset + margin
	a.printf("waiting for the 5h window to reset (~%s, in %s)\n", atClock(target), hours(target-a.time()))
	spent := s.Five >= 100
	for left := target - a.time(); left > 0; left = target - a.time() {
		a.sleep(seconds(min(left, every)))
		if spent || a.time() >= target {
			continue
		}
		log, err := a.entries()
		if err != nil {
			return err
		}
		if len(running(log)) == 0 {
			continue
		}
		r, err := a.snapshot(fresh)
		if err != nil {
			return err
		}
		spent = r.Five >= 100
		if open := weekResets(log, r.T); r.Week >= 100 && len(open) > 0 {
			a.redeemNow(r, open[0])
			return nil
		}
	}
	n, err := a.confirmReset(s, "five")
	if err != nil {
		return err
	}
	if n.Week >= 100 {
		log, err := a.entries()
		if err != nil {
			return err
		}
		if open := weekResets(log, n.T); len(open) > 0 {
			a.redeemNow(n, open[0])
			return nil
		}
		if n, err = a.waitWeek(n, every, margin); err != nil {
			return err
		}
	}
	return a.wake(n)
}

func (a *app) redeemNow(r Entry, open *Reset) {
	a.printf("the week is spent (%s) and limit reset %s is open: have it redeemed in Settings > Usage (web or desktop app), then run `claude-quota wait` in the background again. It hands out the work once the week is refilled.\n", atClock(r.T), open.ID)
}

// wake shows the windows, the retrospective of the window that just closed, and hands out the
// work.
func (a *app) wake(n Entry) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	if err := a.showStatus(n, a.pace(log).target); err != nil {
		return err
	}
	a.println("")
	if ends := closedWindows(log, a.time()); len(ends) > 0 {
		for _, l := range a.retro(log, ends[len(ends)-1]) {
			a.println(l)
		}
		a.println("")
	}
	return a.handOut(false)
}

// waitWeek sleeps while the week is spent: until a reset that refills it is redeemed, taking a
// reading every so often to see it, or else until the week resets.
func (a *app) waitWeek(s Entry, every, margin float64) (Entry, error) {
	log, err := a.entries()
	if err != nil {
		return s, err
	}
	end := *s.WeekReset + margin
	open := weekResets(log, s.T)
	if len(open) > 0 {
		a.printf("the week is spent: waiting until limit reset %s is redeemed (Settings > Usage, web or desktop app) or the week resets in %s\n", open[0].ID, hours(end-a.time()))
	} else {
		a.printf("the week is spent until it resets (~%s, in %s)\n", at(end).Format("Jan 02 15:04"), hours(end-a.time()))
	}
	for left := end - a.time(); left > 0; left = end - a.time() {
		a.sleep(seconds(min(left, every)))
		if len(open) == 0 || a.time() >= end {
			continue
		}
		r, err := a.snapshot(fresh)
		if err != nil {
			return r, err
		}
		if r.Week < 100 || !sameWindow(s, r, "week") {
			return r, nil
		}
	}
	return a.confirmReset(s, "week")
}

// confirmReset: a reading after window w of s reset. The reading may lag the reset by a minute
// or two.
func (a *app) confirmReset(s Entry, w string) (Entry, error) {
	n := s
	var err error
	for i := 0; i < 15; i++ {
		if n, err = a.snapshot(0); err != nil {
			return n, err
		}
		if *n.reset(w) > *s.reset(w)+60 || n.level(w) < s.level(w) {
			break
		}
		a.sleep(120 * time.Second)
	}
	return n, nil
}

// deadline: an expiry as Settings > Usage shows it, in local time. A bare date means its
// start, so a reset is never planned past the moment it lapses.
func deadline(s string) (float64, error) {
	t, ok := parseISO(s, time.Local)
	if !ok {
		return 0, die("expiry must be a date or date and time, e.g. 2026-10-22 or 2026-10-22T18:00, got %s", pyRepr(s))
	}
	return float64(t.UnixMicro()) / 1e6, nil
}

func (a *app) cmdResetAdd(p *parsed) error {
	window := map[string]string{"week": "week", "5h": "five", "both": "both"}[*p.str("window")]
	exp, err := deadline(*p.str("expires"))
	if err != nil {
		return err
	}
	id := a.newID("r")
	if err := a.appendEntry(map[string]any{"t": a.time(), "kind": "reset", "id": id, "window": window, "expires": exp, "note": nullable(p.str("note"))}); err != nil {
		return err
	}
	a.println(id)
	return nil
}

func (a *app) cmdResetUsed(p *parsed) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	id := *p.str("id")
	found := false
	for _, r := range resets(log) {
		found = found || r.ID == id
	}
	if !found {
		return die("no reset %s; `claude-quota reset` lists them", pyRepr(id))
	}
	return a.appendEntry(map[string]any{"t": a.time(), "kind": "redeem", "id": id})
}

func (a *app) cmdResetList() error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	now := a.time()
	for _, r := range resets(log) {
		name := map[string]string{"week": "week", "five": "5h", "both": "both"}[r.Window]
		var state string
		switch {
		case r.Used != 0:
			state = "redeemed " + at(r.Used).Format("01-02 15:04")
		case r.Expires <= now:
			state = "lapsed"
		default:
			state = "open, " + hours(r.Expires-now) + " left"
		}
		line := fmt.Sprintf("%s  %-4s  expires %s  %s", r.ID, name, at(r.Expires).Format("2006-01-02 15:04"), state)
		if n := str(r.Note); n != "" {
			line += "  " + n
		}
		a.println(line)
	}
	return nil
}

func (a *app) cmdSprintOn(p *parsed) error {
	s, err := a.snapshot(fresh)
	if err != nil {
		return err
	}
	log, err := a.entries()
	if err != nil {
		return err
	}
	var until float64
	if u := p.str("until"); u != nil {
		if until, err = deadline(*u); err != nil {
			return err
		}
	} else {
		live := liveResets(log, s.T)
		if len(live) == 0 {
			return die("no open limit reset to end the sprint with: give --until, or log the reset first (`claude-quota reset add`)")
		}
		for _, r := range live {
			end := r.Expires
			if r.Window != "five" { // a week refilled before the reset lapses lasts until the week resets
				end = *s.WeekReset
				for end < r.Expires {
					end += 7 * 86400
				}
			}
			until = max(until, end)
		}
	}
	now := a.time()
	if until <= now {
		return die("the sprint would end at %s, which is past", at(until).Format("2006-01-02 15:04"))
	}
	if err := a.appendEntry(map[string]any{"t": now, "kind": "sprint", "expires": until, "note": nullable(p.str("note"))}); err != nil {
		return err
	}
	a.printf("sprint on until %s (in %s)\n", at(until).Format("Mon Jan 02 15:04"), hours(until-now))
	return nil
}

func (a *app) cmdSprintOff() error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	now := a.time()
	if sprintAt(log, now) == nil {
		a.println("no sprint in force")
		return nil
	}
	if err := a.appendEntry(map[string]any{"t": now, "kind": "sprint", "expires": now, "note": nil}); err != nil {
		return err
	}
	a.println("sprint off")
	return nil
}

func (a *app) cmdSprintShow() error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	now := a.time()
	sp := sprintAt(log, now)
	if sp == nil {
		a.println("no sprint in force")
		return nil
	}
	line := fmt.Sprintf("sprint until %s (in %s)", at(sp.Expires).Format("Mon Jan 02 15:04"), hours(sp.Expires-now))
	if n := str(sp.Note); n != "" {
		line += ": " + n
	}
	a.println(line)
	return nil
}

func (a *app) cmdLog(p *parsed) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	n := 20
	if v := p.str("n"); v != nil {
		n, _ = strconv.Atoi(strings.TrimSpace(*v))
	}
	switch { // Python's log[-n:]
	case n == 0:
	case n > 0:
		log = log[max(0, len(log)-n):]
	default:
		log = log[min(len(log), -n):]
	}
	for _, e := range log {
		when := at(e.T).Format("01-02 15:04")
		switch e.Kind {
		case "snap":
			line := fmt.Sprintf("%s  snap   5h %3.0f%%  week %3.0f%%", when, e.Five, e.Week)
			if e.Load != nil && e.Ncpu != nil {
				line += fmt.Sprintf("  load %.1f/%.0f", *e.Load, *e.Ncpu)
			}
			a.println(line)
		case "note":
			a.printf("%s  note   %s\n", when, str(e.Note))
		case "start":
			a.printf("%s  start  %s  %s:%s  %s\n", when, e.ID, e.Model, e.task(), e.Label)
		case "reset":
			a.printf("%s  reset  %s  %s until %s\n", when, e.ID, e.Window, at(e.Expires).Format("01-02 15:04"))
		case "redeem":
			a.printf("%s  redeem %s\n", when, e.ID)
		case "suspend":
			line := fmt.Sprintf("%s  pause  %s", when, e.ID)
			if n := str(e.Note); n != "" {
				line += "  " + n
			}
			a.println(line)
		case "queue":
			a.printf("%s  queue  %s  %s:%s  %s\n", when, e.ID, e.Model, e.task(), e.Label)
		case "resume", "drop":
			line := fmt.Sprintf("%s  %-6s %s", when, e.Kind, e.ID)
			if n := str(e.Note); n != "" {
				line += "  " + n
			}
			a.println(line)
		case "sprint":
			a.printf("%s  sprint until %s\n", when, at(e.Expires).Format("01-02 15:04"))
		default:
			tok := 0.0
			if e.Tokens != nil {
				tok = *e.Tokens
			}
			a.printf("%s  end    %s  %.0fk  %s\n", when, e.ID, tok/1e3, str(e.Outcome))
		}
	}
	return nil
}

// cmdResume logs one agent resumed: one suspended, one the limit stopped (logged suspended from
// the reading that caught it), or one that finished and was sent back to work.
func (a *app) cmdResume(id string, note *string) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	ag := agents(log).m[id]
	if ag == nil {
		return die("no agent %s; `claude-quota status` lists the open ones", pyRepr(id))
	}
	after := ""
	switch {
	case suspended(ag):
	case ag.End == 0:
		t, why, ok := stoppedAt(ag, snapshots(log))
		if !ok {
			return die("%s is running: nothing to resume", id)
		}
		if err := a.appendEntry(map[string]any{"t": t, "kind": "suspend", "id": id, "ref": nil, "note": "stopped by " + why}); err != nil {
			return err
		}
	default:
		after = "; it runs again until its next `claude-quota end`, whose tokens add to its first run's"
	}
	if err := a.appendEntry(map[string]any{"t": a.time(), "kind": "resume", "id": id, "note": nullable(note)}); err != nil {
		return err
	}
	a.printf("%s %s: resume %d%s\n", id, ag.Label, ag.Resumes+1, after)
	return nil
}

func (a *app) cmdNote(p *parsed) error {
	text := strings.TrimSpace(strings.Join(p.vals["text"], " "))
	if text == "" {
		return die("a note needs some text")
	}
	return a.appendEntry(map[string]any{"t": a.time(), "kind": "note", "note": text})
}

// closedWindows: the ends of the windows closed by now, oldest first.
func closedWindows(log []Entry, now float64) []float64 {
	var out []float64
	for _, e := range windowEnds(log) {
		if e <= now {
			out = append(out, e)
		}
	}
	return out
}

func (a *app) cmdRetro(p *parsed) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	now := a.time()
	var ends []float64
	switch w := p.str("when"); {
	case w != nil:
		t, err := deadline(*w)
		if err != nil {
			return err
		}
		end, ok := windowAt(log, t)
		if !ok {
			return die("no 5h window with readings at or before %s", *w)
		}
		ends = []float64{end}
	default:
		n := 1
		if v := p.str("n"); v != nil {
			n, _ = strconv.Atoi(strings.TrimSpace(*v))
		}
		ends = closedWindows(log, now)
		if len(ends) > n {
			ends = ends[len(ends)-max(n, 1):]
		}
	}
	if len(ends) == 0 {
		a.println("no closed 5h window with readings yet")
		return nil
	}
	for i, e := range ends {
		if i > 0 {
			a.println("")
		}
		lines := a.retro(log, e)
		if e > now {
			lines[0] += " (still open)"
		}
		for _, l := range lines {
			a.println(l)
		}
	}
	return nil
}

func (a *app) cmdReview(p *parsed) error {
	log, err := a.entries()
	if err != nil {
		return err
	}
	n := 6
	if v := p.str("n"); v != nil {
		n, _ = strconv.Atoi(strings.TrimSpace(*v))
	}
	out := ""
	if o := p.str("out"); o != nil {
		out = *o
	}
	path, err := a.review(log, max(n, 1), out)
	if err != nil {
		return err
	}
	a.println(path)
	return nil
}
