package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local)

// fixture is a projects root, home, vault and Claude folder in temp dirs, so
// tests never read or write the real ones.
type fixture struct {
	t                            *testing.T
	root, home, vault, claudeDir string
	env                          map[string]string
	calls                        []string // what was asked of the backlog CLI
}

// fakeBacklog stands in for the backlog CLI, which CI doesn't have: it writes
// what init and doc create do, and records the rest.
func (f *fixture) fakeBacklog(dir string, args ...string) (string, error) {
	rel, _ := filepath.Rel(f.root, dir)
	f.calls = append(f.calls, rel+": "+strings.Join(args, " "))
	switch args[0] {
	case "init":
		prefix := args[slices.Index(args, "--task-prefix")+1]
		write(f.t, filepath.Join(dir, "backlog", "config.yml"), fmt.Sprintf("project_name: %q\nstatuses: [\"To Do\", \"In Progress\", \"Done\"]\ntask_prefix: %q\n", args[1], prefix))
	case "doc":
		write(f.t, filepath.Join(dir, "backlog", "docs", "Project.md"), "---\nid: doc-1\ntitle: Project\ncreated_date: '2026-11-20T11:00:00Z'\n---\n")
	}
	return "ok", nil
}

// track gives a project a backlog: extra is Project.md's frontmatter, tasks are
// whole files.
func (f *fixture) track(id, prefix, extra, body string, tasks ...string) string {
	f.t.Helper()
	dir := f.project(id, nil)
	f.backlogIn(dir, filepath.Base(dir), prefix, extra, body, tasks...)
	return dir
}

func (f *fixture) backlogIn(dir, name, prefix, extra, body string, tasks ...string) {
	f.t.Helper()
	write(f.t, filepath.Join(dir, "backlog", "config.yml"), fmt.Sprintf("project_name: %q\nstatuses: [\"To Do\", \"In Progress\", \"Done\"]\ntask_prefix: %q\n", name, prefix))
	write(f.t, filepath.Join(dir, "backlog", "docs", "Project.md"), "---\nid: doc-1\ntitle: Project\ncreated_date: '2026-10-01T10:00:00Z'\n"+extra+"---\n"+body)
	for i, t := range tasks {
		write(f.t, filepath.Join(dir, "backlog", "tasks", fmt.Sprintf("%s-%d - x.md", prefix, i+1)), t)
	}
}

// taskFile is a task as Backlog.md writes one.
func taskFile(id, title, status, extra, body string) string {
	return "---\nid: " + id + "\ntitle: " + title + "\nstatus: " + status + "\nassignee: []\ncreated_date: '2026-10-02T10:00:00Z'\n" + extra + "---\n" + body
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := realpath(t, t.TempDir())
	f := &fixture{
		t:         t,
		root:      filepath.Join(base, "projects"),
		home:      filepath.Join(base, "home"),
		vault:     filepath.Join(base, "vault"),
		claudeDir: filepath.Join(base, "home", ".claude"),
	}
	f.env = map[string]string{
		"HOME":                f.home,
		"PROJECT_BOARD_ROOT":  f.root,
		"PROJECT_BOARD_VAULT": f.vault,
	}
	for _, d := range []string{f.root, f.home, f.vault} {
		mkdir(t, d)
	}
	return f
}

func (f *fixture) app(cwd string) (*app, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return &app{
		stdout:  &out,
		stderr:  &errOut,
		getenv:  func(k string) string { return f.env[k] },
		cwd:     cwd,
		now:     func() time.Time { return fixedNow },
		openURL: func(string) error { return nil },
		backlog: f.fakeBacklog,
	}, &out, &errOut
}

func (f *fixture) run(cwd string, args ...string) (string, string, int) {
	f.t.Helper()
	a, out, errOut := f.app(cwd)
	code := a.run(args)
	return out.String(), errOut.String(), code
}

func (f *fixture) mustRun(cwd string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.run(cwd, args...)
	if code != 0 {
		f.t.Fatalf("project-board %v: exit %d: %s", args, code, errOut)
	}
	return out
}

func (f *fixture) config() *config {
	a, _, _ := f.app(f.root)
	return a.config()
}

// project makes <root>/<id> with the given files (path → content).
func (f *fixture) project(id string, files map[string]string) string {
	f.t.Helper()
	dir := filepath.Join(f.root, filepath.FromSlash(id))
	mkdir(f.t, dir)
	for name, content := range files {
		write(f.t, filepath.Join(dir, name), content)
	}
	return dir
}

func (f *fixture) board() *board {
	f.t.Helper()
	b, err := f.config().buildBoard()
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

func (b *board) card(t *testing.T, id string) *card {
	t.Helper()
	for _, c := range b.Projects {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no card %s on the board", id)
	return nil
}

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func realpath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestFront(t *testing.T) {
	in := "---\r\nid: X-1\r\ntitle: >-\r\n  A long title: with 'quotes'\r\n  over two lines\r\nempty: []\r\nflow: [a, 'b, c', \"d\"]\r\nlist:\r\n  - one\r\n  - >-\r\n    two\r\n    lines\r\nlinks:\r\n  live: https://x.example/a:b\r\n  'odd key': 'it''s'\r\nhistory:\r\n  - at: '2026-01-01'\r\n    status: Done\r\n---\r\nbody\r\n---\r\nmore\r\n"
	f, ok := parseFront([]byte(in))
	if !ok {
		t.Fatal("no frontmatter found")
	}
	if got := f.str("title"); got != "A long title: with 'quotes' over two lines" {
		t.Errorf("folded title = %q", got)
	}
	if got := f.list("flow"); !slices.Equal(got, []string{"a", "b, c", "d"}) {
		t.Errorf("flow = %q", got)
	}
	if got := f.list("list"); !slices.Equal(got, []string{"one", "two lines"}) {
		t.Errorf("list = %q", got)
	}
	if got := f.list("empty"); len(got) != 0 {
		t.Errorf("empty = %q", got)
	}
	if got := f.dict("links"); len(got) != 2 || got["live"] != "https://x.example/a:b" || got["odd key"] != "it's" {
		t.Errorf("links = %q", got)
	}
	if f.body != "body\n---\nmore\n" {
		t.Errorf("body = %q", f.body)
	}
	if string(f.bytes()) != strings.ReplaceAll(in, "\r\n", "\n") {
		t.Errorf("unchanged frontmatter came back different:\n%s", f.bytes())
	}

	f.setStr("title", "it's: #new")
	f.setStr("id", "")
	f.setList("list", []string{"-x", "plain words"})
	f.setDict("links", map[string]string{"b": "2", "a": "https://a"})
	f.setFlag("pinned", true)
	g, _ := parseFront(f.bytes())
	if g.str("title") != "it's: #new" || g.key("id") != nil || !slices.Equal(g.list("list"), []string{"-x", "plain words"}) || g.dict("links")["a"] != "https://a" || !g.flag("pinned") || g.body != f.body {
		t.Errorf("after set:\n%s", f.bytes())
	}
	if _, ok := parseFront([]byte("# no frontmatter\nid: x\n")); ok {
		t.Error("found frontmatter where there is none")
	}
}

const noteBody = `
## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Close this?
And say why.
<!-- SECTION:DESCRIPTION:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: @owner
created: 2026-10-05T10:00:00Z

---

Any news?

---

author: @claude
created: 2026-10-06T10:00:00Z

---

Soon.

---
<!-- COMMENTS:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-10-03T10:00:00Z

> Which one?
> The red or the blue?

Answered 2026-10-04T10:00:00Z by @owner

> Red

### Q2

Asked 2026-10-07T10:00:00Z by @claude

> Sure?
<!-- SECTION:QUESTIONS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Closed it.
<!-- SECTION:FINAL_SUMMARY:END -->
`

func TestParseTask(t *testing.T) {
	st := []string{"To Do", "In Progress", "Done"}
	n := parseTask([]byte(taskFile("tool-3", "Close this?", "To Do", "labels:\n  - note\ndependencies: []\nworkflow_history:\n  - at: '2026-10-02T10:00:00Z'\n    status: To Do\n  - at: '2026-10-05T12:00:00Z'\n    from: To Do\n    status: Done\n  - at: '2026-10-06T00:00:00Z'\n    from: Done\n    status: To Do\n", noteBody)), st)
	if n.ID != "TOOL-3" || n.Stage != stageTodo || n.Text != "Close this?\nAnd say why." {
		t.Errorf("task = %+v", n)
	}
	if len(n.Questions) != 1 || n.Questions[0].N != 2 || n.Questions[0].Text != "Sure?" || noteState(n) != "asked" {
		t.Errorf("questions = %+v", n.Questions)
	}
	var got []string
	for _, m := range n.Thread {
		got = append(got, m.From+": "+m.Text)
	}
	want := []string{"agent: Which one?\nThe red or the blue?", "owner: Red", "owner: Any news?", "agent: Closed it.", "agent: Soon.", "agent: Sure?"}
	if !slices.Equal(got, want) {
		t.Errorf("thread = %q\nwant %q", got, want)
	}
	if parseTask([]byte("# not a task\n"), st) != nil {
		t.Error("a file without frontmatter parsed as a task")
	}
	long := parseTask([]byte(taskFile("T-1", "x", "Doing it", "", "<!-- SECTION:DESCRIPTION:BEGIN -->\n"+strings.Repeat("æ", 700)+"\n<!-- SECTION:DESCRIPTION:END -->\n")), st)
	if long.Stage != stageDoing || len([]rune(long.Text)) != maxExcerpt+1 {
		t.Errorf("long task: stage %s, %d characters", long.Stage, len([]rune(long.Text)))
	}
}

// An answer given on the board waits for Claude until it comments or asks more.
func TestAnswersAreQueued(t *testing.T) {
	st := []string{"To Do", "In Progress", "Done"}
	const (
		asked    = "### Q1\n\nAsked 2026-10-03T10:00:00Z by @claude\n\n> Red or blue?\n\n"
		answered = "Answered 2026-10-04T10:00:00Z by @owner\n\n> Red\n> of course\n\n"
	)
	comment := func(author, at string) string {
		return "<!-- COMMENTS:BEGIN -->\nauthor: " + author + "\ncreated: " + at + "\n\n---\n\nx\n\n---\n<!-- COMMENTS:END -->\n"
	}
	for _, tc := range []struct {
		name, status, questions, comments string
		want                              int
	}{
		{"not answered", "To Do", asked, "", 0},
		{"answered", "To Do", asked + answered, "", 1},
		{"in progress", "In Progress", asked + answered, "", 1},
		{"done", "Done", asked + answered, "", 0},
		{"written down from the chat", "To Do", asked + strings.Replace(answered, "@owner", "@jonas", 1), "", 0},
		{"Claude commented before", "To Do", asked + answered, comment("@claude", "2026-10-04T09:00:00Z"), 1},
		{"Claude commented since", "To Do", asked + answered, comment("@claude", "2026-10-05T10:00:00Z"), 0},
		{"the owner commented since", "To Do", asked + answered, comment("@owner", "2026-10-05T10:00:00Z"), 1},
		{"one of two asked together", "To Do", asked + answered + "### Q2\n\nAsked 2026-10-03T10:00:05Z by @claude\n\n> Matt?\n", "", 1},
		{"Claude asked more since", "To Do", asked + answered + "### Q2\n\nAsked 2026-10-05T10:00:00Z by @claude\n\n> Matt?\n", "", 0},
	} {
		body := tc.comments + "<!-- SECTION:QUESTIONS:BEGIN -->\n" + tc.questions + "<!-- SECTION:QUESTIONS:END -->\n"
		got := parseTask([]byte(taskFile("T-1", "Paint", tc.status, "", body)), st).Answered
		if len(got) != tc.want || tc.want == 1 && (got[0].N != 1 || got[0].Answer != "Red\nof course") {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}

	f := newFixture(t)
	f.track("home/shed", "shed", "status: paused\n", "",
		taskFile("SHED-1", "Paint", "To Do", "", "<!-- SECTION:QUESTIONS:BEGIN -->\n"+asked+answered+"<!-- SECTION:QUESTIONS:END -->\n"))
	out := f.mustRun(f.root, "notes")
	for _, want := range []string{"cd " + filepath.Join(f.root, "home", "shed"), "SHED-1  Paint", "Q1: Red or blue?", "Red\n      of course", "1 answered task on 1 project"} {
		if !strings.Contains(out, want) {
			t.Errorf("notes lacks %q:\n%s", want, out)
		}
	}
	if out := f.mustRun(f.root, "list"); !strings.Contains(out, "1 answered task for Claude") {
		t.Errorf("list:\n%s", out)
	}
}

func TestNextTask(t *testing.T) {
	f := newFixture(t)
	f.track("code/x", "x", "status: waiting\n", "",
		taskFile("X-1", "low", "To Do", "priority: low\nordinal: 1000\n", ""),
		taskFile("X-2", "blocked", "To Do", "priority: high\ndependencies:\n  - X-1\n", ""),
		taskFile("X-3", "plain", "To Do", "ordinal: 3000\ndependencies:\n  - X-9\n", ""), // X-9 is gone, so it blocks nothing
		taskFile("X-4", "due", "To Do", "ordinal: 4000\ndue_date: '2026-11-22'\n", ""),
		taskFile("X-5", "Parcel from Sam", "To Do", "priority: high\nlabels:\n  - waiting\n", ""),
		taskFile("X-6", "later", "To Do", "priority: high\nlabels: [deferred]\n", ""),
		taskFile("X-7", "a note", "To Do", "priority: high\nlabels: [note]\n", ""),
		taskFile("X-8", "finished", "Done", "", ""),
	)
	cd := f.board().card(t, "code/x")
	var order []string
	for _, x := range cd.Tasks {
		order = append(order, x.ID)
	}
	if want := []string{"X-2", "X-5", "X-6", "X-4", "X-3", "X-1"}; !slices.Equal(order, want) {
		t.Errorf("order = %q, want %q", order, want)
	}
	if cd.Next == nil || cd.Next.ID != "X-4" {
		t.Errorf("next = %+v", cd.Next)
	}
	if !slices.Equal(cd.WaitingOn, []string{"Parcel from Sam"}) || cd.Counts != (counts{Todo: 6, Done: 1, Due: 1}) || len(cd.Notes) != 1 {
		t.Errorf("waiting %q, counts %+v, %d notes", cd.WaitingOn, cd.Counts, len(cd.Notes))
	}
	write(t, filepath.Join(f.root, "code/x/backlog/tasks/x-1 - x.md"), taskFile("X-1", "low", "In Progress", "priority: low\n", ""))
	if cd := f.board().card(t, "code/x"); cd.Next.ID != "X-1" {
		t.Errorf("a task in progress comes first, got %s", cd.Next.ID)
	}
}

func TestFind(t *testing.T) {
	f := newFixture(t)
	edh := f.track("code/edh.land", "edh", "status: live\n", "")
	f.backlogIn(edh, "EDH Land", "edh", "status: live\n", "")
	mkdir(t, filepath.Join(edh, "src", "app"))
	f.project("code/blocks", nil)
	f.project("3d/blocks", nil)
	f.project("home/music", nil)
	f.project(".hidden/x", nil)
	f.project("llm-sessions/x", nil)
	c := f.config()
	cases := []struct {
		cwd, arg, want string
	}{
		{f.root, "code/edh.land", "code/edh.land"},
		{f.root, "edh.land", "code/edh.land"},
		{f.root, "EDH Land", "code/edh.land"},
		{f.root, "edh land", "code/edh.land"}, // no exact match: case-insensitive name
		{f.root, "music", "home/music"},
		{edh, "", "code/edh.land"},
		{edh, ".", "code/edh.land"},
		{filepath.Join(edh, "src", "app"), "", "code/edh.land"},
		{filepath.Join(edh, "src", "app"), "..", "code/edh.land"},
		{f.root, edh, "code/edh.land"},
		{f.root, filepath.Join(edh, "src"), "code/edh.land"},
		{filepath.Join(f.root, "code"), "edh.land/src", "code/edh.land"},
	}
	for _, tc := range cases {
		a, _, _ := f.app(tc.cwd)
		got, err := a.find(c, tc.arg)
		if err != nil || got.id != tc.want {
			t.Errorf("find(%q) in %s = %q, %v; want %q", tc.arg, tc.cwd, got.id, err, tc.want)
		}
	}
	bad := []struct{ cwd, arg string }{
		{f.root, "blocks"},                          // ambiguous: code/blocks and 3d/blocks
		{f.root, "nope"},                            // nothing
		{f.root, ""},                                // the root isn't a project
		{filepath.Join(f.root, "code"), ""},         // a category isn't one
		{t.TempDir(), ""},                           // outside the root
		{filepath.Join(f.root, ".hidden", "x"), ""}, // dot folders aren't projects
		{f.root, "llm-sessions/x"},
		{f.root, "../../etc"},
	}
	for _, tc := range bad {
		a, _, _ := f.app(tc.cwd)
		if got, err := a.find(c, tc.arg); err == nil {
			t.Errorf("find(%q) in %s = %q, want an error", tc.arg, tc.cwd, got.id)
		}
	}
}

func TestWarnings(t *testing.T) {
	days := func(n int) *int { return &n }
	next := &task{Title: "x"}
	cases := []struct {
		name string
		card card
		want []string
	}{
		{"untracked", card{Untracked: true}, []string{"untracked"}},
		{"dirty and ahead", card{Status: "live", Facts: facts{Git: &gitFacts{Dirty: 2, Ahead: 1, Upstream: true, LastCommit: &commit{}}}}, []string{"uncommitted", "unpushed"}},
		{"commits, no upstream", card{Status: "live", Facts: facts{Git: &gitFacts{LastCommit: &commit{}}}}, []string{"unpushed"}},
		{"no commits, no upstream", card{Status: "live", Facts: facts{Git: &gitFacts{}}}, []string{}},
		{"stale", card{Status: "active", Next: next, Facts: facts{DaysIdle: days(22)}}, []string{"stale"}},
		{"three weeks is not stale", card{Status: "active", Next: next, Facts: facts{DaysIdle: days(21)}}, []string{}},
		{"paused is never stale", card{Status: "paused", Next: next, Facts: facts{DaysIdle: days(200)}}, []string{}},
		{"no next", card{Status: "waiting"}, []string{"no-next"}},
		{"vault next counts", card{Status: "paused", Facts: facts{Vault: &vaultFacts{NextAction: "do it"}}}, []string{}},
		{"done needs no next", card{Status: "done"}, []string{}},
	}
	for _, tc := range cases {
		if got := warnings(&tc.card); !slices.Equal(got, tc.want) {
			t.Errorf("%s: warnings = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSnapshotEscapesScriptClose(t *testing.T) {
	tmpl := []byte("<html><body>" + placeholder + "</body></html>")
	b := &board{Generated: "now", Projects: []*card{{ID: "code/x", Name: "</script><script>alert(1)</script>", Summary: "a & b <!--"}}}
	page, err := snapshot(tmpl, b)
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	if strings.Count(s, "</script>") != 1 {
		t.Errorf("data broke out of the script element:\n%s", s)
	}
	if strings.Contains(s, "<!--") || strings.Contains(s, ">null<") {
		t.Errorf("unescaped < or placeholder left:\n%s", s)
	}
	start := strings.Index(s, `application/json">`) + len(`application/json">`)
	end := strings.Index(s, "</script>")
	var back board
	if err := json.Unmarshal([]byte(s[start:end]), &back); err != nil {
		t.Fatalf("inlined data isn't JSON: %v", err)
	}
	if back.Projects[0].Name != b.Projects[0].Name {
		t.Errorf("name came back as %q", back.Projects[0].Name)
	}
	if _, err := snapshot([]byte("<html></html>"), b); err == nil {
		t.Error("a template without the placeholder was accepted")
	}
	if !bytes.Contains(boardHTML, []byte(placeholder)) {
		t.Error("the embedded board.html lacks the snapshot placeholder")
	}
}

func TestParseIndex(t *testing.T) {
	idx := `# Session log

One line per Claude Code session, newest first.

- 2026-11-19 [Tree: the \[+\] on touch](2026-11-19-tree.md): Touch screens get the +. Open: why.
- 2026-11-15 [Fold switches](2026-11-15-fold.md): Big decks fold.
- 2026-11-13 [Baseline](2026-11-13-baseline.md):
- a line someone typed by hand
`
	got := parseIndex([]byte(idx))
	if len(got) != 4 {
		t.Fatalf("got %d entries: %+v", len(got), got)
	}
	want := logEntry{Date: "2026-11-19", Title: "Tree: the [+] on touch", Summary: "Touch screens get the +. Open: why.", File: "2026-11-19-tree.md"}
	if got[0] != want {
		t.Errorf("first entry = %+v, want %+v", got[0], want)
	}
	if got[2].Summary != "" || got[2].Title != "Baseline" {
		t.Errorf("entry without summary = %+v", got[2])
	}
	if got[3].Title != "a line someone typed by hand" || got[3].Date != "" {
		t.Errorf("free-form line = %+v", got[3])
	}
}

func TestOpenNotes(t *testing.T) {
	session := `---
title: "x"
---

## Decisions

- not this one

## Open

- First open item
  that wraps onto a second line.
- Second item

Some paragraph that isn't a bullet.

* Third, star bullet

## Learnings

- not this either

## 2026-11-07, resumed

### Open

- Added on resume
- Second item
`
	got := openNotes([]byte(session))
	want := []string{"First open item that wraps onto a second line.", "Second item", "Third, star bullet", "Added on resume"}
	if !slices.Equal(got, want) {
		t.Errorf("openNotes = %q\nwant %q", got, want)
	}
	if got := openNotes([]byte("## Decisions\n\n- x\n")); len(got) != 0 {
		t.Errorf("no Open section gave %q", got)
	}
}

func TestLogFacts(t *testing.T) {
	f := newFixture(t)
	f.project("code/x", map[string]string{
		"llm-sessions/INDEX.md":        "# Session log\n\n- 2026-11-19 [B](2026-11-19-b.md): b.\n- 2026-11-18 [A](2026-11-18-a.md): a.\n",
		"llm-sessions/2026-11-19-b.md": "## Open\n\n- newest open\n",
		"llm-sessions/2026-11-18-a.md": "## Open\n\n- older open\n",
	})
	f.project("code/noindex", map[string]string{
		"llm-sessions/2026-10-01-old.md": "## Open\n\n- old\n",
		"llm-sessions/2026-10-02-new.md": "## Open\n\n- new\n",
	})
	b := f.board()
	l := b.card(t, "code/x").Facts.Log
	if l == nil || l.Entries != 2 || len(l.Recent) != 2 || l.Recent[0].Title != "B" || !slices.Equal(l.Open, []string{"newest open"}) {
		t.Errorf("log = %+v", l)
	}
	if l := b.card(t, "code/noindex").Facts.Log; l == nil || l.Entries != 0 || !slices.Equal(l.Open, []string{"new"}) {
		t.Errorf("log without INDEX.md = %+v", l)
	}
}

func TestVaultLinking(t *testing.T) {
	f := newFixture(t)
	kindle := f.project("electronics/kindle", nil)
	f.project("electronics/blinkeball", nil)
	f.project("home/house", nil)
	f.project("home/other", nil)
	write(t, filepath.Join(f.vault, "Projects", "Kindle.md"), "---\nfolder: ~/../"+filepath.Base(f.home)+"/../projects/electronics/kindle\nsessions:\n  - abc\n---\n# Kindle\n\n- [ ] Charge each unit\n- [x] Done already\n  - [ ] Nested task\n- not a task\n")
	write(t, filepath.Join(f.vault, "Archive", "Old", "Blink.md"), "---\nfolder: \""+filepath.Join(f.root, "electronics", "blinkeball")+"/\"\n---\n- [ ] Cut one open\n")
	write(t, filepath.Join(f.vault, "Projects", "Unlinked.md"), "---\nfolder: ~/elsewhere\n---\n- [ ] nope\n")
	write(t, filepath.Join(f.vault, "Someday", "House.md"), "# House\n\n- [ ] Top task\n\n## Kitchen\n\n- [ ] Paint\n### Details\n- [ ] Buy brushes\n\n## Garden\n\n- [ ] Mow\n")
	f.track("home/house", "house", "status: paused\nlinks:\n  vault: 'Someday/House.md#Kitchen'\n", "")
	f.track("home/other", "other", "status: paused\nlinks:\n  vault: Someday/House\n", "")
	b := f.board()

	v := b.card(t, "electronics/kindle").Facts.Vault
	if v == nil {
		t.Fatalf("kindle not linked (folder %s)", kindle)
	}
	if v.Note != "Projects/Kindle.md" || !slices.Equal(v.OpenTasks, []string{"Charge each unit", "Nested task"}) || v.NextAction != "Charge each unit" {
		t.Errorf("kindle vault = %+v", v)
	}
	wantURL := "obsidian://open?vault=vault&file=Projects%2FKindle"
	if v.URL != wantURL {
		t.Errorf("url = %s, want %s", v.URL, wantURL)
	}
	if v := b.card(t, "electronics/blinkeball").Facts.Vault; v == nil || v.Note != "Archive/Old/Blink.md" {
		t.Errorf("quoted absolute folder with trailing slash not linked: %+v", v)
	}
	if v := b.card(t, "home/house").Facts.Vault; v == nil || v.Heading != "Kitchen" || !slices.Equal(v.OpenTasks, []string{"Paint", "Buy brushes"}) {
		t.Errorf("links.vault with heading = %+v", v)
	}
	if v := b.card(t, "home/other").Facts.Vault; v == nil || v.Note != "Someday/House.md" || len(v.OpenTasks) != 4 {
		t.Errorf("links.vault without .md = %+v", v)
	}
	if got := obsidianURL("Jonas' vault", "Projects/Finance & benefits.md"); got != "obsidian://open?vault=Jonas%27%20vault&file=Projects%2FFinance%20%26%20benefits" {
		t.Errorf("obsidianURL = %s", got)
	}

	// No vault: skipped silently.
	f.env["PROJECT_BOARD_VAULT"] = filepath.Join(t.TempDir(), "absent")
	if v := f.board().card(t, "electronics/kindle").Facts.Vault; v != nil {
		t.Errorf("absent vault gave %+v", v)
	}
}

func TestClaudeFacts(t *testing.T) {
	f := newFixture(t)
	dir := f.project("3d/blåbær sign", nil)
	if got, want := claudeSlug("/Users/jonas/Desktop/projects/3d/blåbær-mailbox-sign"), "-Users-jonas-Desktop-projects-3d-bl-b-r-mailbox-sign"; got != want {
		t.Errorf("claudeSlug = %s, want %s", got, want)
	}
	cdir := filepath.Join(f.claudeDir, "projects", claudeSlug(dir))
	write(t, filepath.Join(cdir, "a.jsonl"), "{}")
	write(t, filepath.Join(cdir, "b.jsonl"), "{}")
	write(t, filepath.Join(cdir, "notes.txt"), "")
	write(t, filepath.Join(cdir, "sub", "c.jsonl"), "{}")
	mkdir(t, filepath.Join(cdir, "memory"))
	newest := fixedNow.Add(-2 * time.Hour)
	if err := os.Chtimes(filepath.Join(cdir, "b.jsonl"), newest, newest); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(cdir, "a.jsonl"), newest.Add(-time.Hour), newest.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	cd := f.board().card(t, "3d/blåbær sign")
	cl := cd.Facts.Claude
	if cl == nil || cl.Sessions != 2 || !cl.Memory || cl.Last != newest.Format(time.RFC3339) {
		t.Errorf("claude = %+v", cl)
	}
	if cd.Facts.DaysIdle == nil || *cd.Facts.DaysIdle != 0 {
		t.Errorf("days_idle = %v", cd.Facts.DaysIdle)
	}
}

func TestWalkSkipsBuildOutput(t *testing.T) {
	f := newFixture(t)
	dir := f.project("cut/tray", map[string]string{
		"tray.svg":                 "<svg/>",
		"node_modules/x/index.js":  "",
		"dist/out.js":              "",
		"backlog/tasks/t-1 - x.md": "",
		".DS_Store":                "",
		"parts/sub/deep/notes.txt": "",
	})
	old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	deep := time.Date(2026, 3, 1, 0, 0, 0, 0, time.Local)
	filepath.WalkDir(dir, func(p string, _ os.DirEntry, _ error) error {
		os.Chtimes(p, old, old)
		return nil
	})
	os.Chtimes(filepath.Join(dir, "parts/sub/deep/notes.txt"), deep, deep)
	recent := time.Now()
	for _, skipped := range []string{"node_modules/x/index.js", "dist/out.js", ".DS_Store", "backlog/tasks/t-1 - x.md"} {
		os.Chtimes(filepath.Join(dir, skipped), recent, recent)
	}
	if got := newestFile(dir, walkCap); !got.Equal(deep) {
		t.Errorf("newest = %v, want %v (skipped folders and .DS_Store are touched now)", got, deep)
	}
	empty := f.project("cut/empty", nil)
	os.Chtimes(empty, old, old)
	if cd := f.board().card(t, "cut/empty"); cd.Facts.LastActivity != old.Format(time.RFC3339) {
		t.Errorf("empty folder last_activity = %q", cd.Facts.LastActivity)
	}
}

func TestParseStatus(t *testing.T) {
	out := strings.Join([]string{
		"# branch.oid 0123",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +2 -1",
		"1 .M N... 100644 100644 100644 abc abc src/with space.go",
		"2 R. N... 100644 100644 100644 abc abc R100 new.go", "old.go",
		"u UU N... 100644 100644 100644 100644 a b c conflict.go",
		"? untracked/",
		"",
	}, "\x00")
	st := parseStatus([]byte(out))
	if st.branch != "main" || !st.upstream || st.ahead != 2 || st.behind != 1 {
		t.Errorf("branch info = %+v", st)
	}
	if want := []string{"src/with space.go", "new.go", "conflict.go", "untracked/"}; !slices.Equal(st.paths, want) {
		t.Errorf("paths = %q, want %q", st.paths, want)
	}
}

func TestHTTPSRemote(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:j0nas/dotfiles.git":       "https://github.com/j0nas/dotfiles",
		"ssh://git@github.com/j0nas/x.git":        "https://github.com/j0nas/x",
		"https://github.com/j0nas/y.git":          "https://github.com/j0nas/y",
		"git@gitlab.com:someone/z.git":            "git@gitlab.com:someone/z.git",
		"https://dev.azure.com/org/_git/acme-app": "https://dev.azure.com/org/_git/acme-app",
	} {
		if got := httpsRemote(in); got != want {
			t.Errorf("httpsRemote(%s) = %s, want %s", in, got, want)
		}
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	base := []string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}
	if out, err := gitCmd(dir, append(base, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestGitFacts(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	// validate runs the tests from the pre-commit hook, where GIT_DIR points at
	// the dotfiles repo; the scan has to ignore it.
	t.Setenv("GIT_DIR", "/nonexistent")
	t.Setenv("GIT_INDEX_FILE", "/nonexistent")
	f := newFixture(t)
	repo := f.project("code/repo", map[string]string{"README.md": "# repo\n"})
	git(t, repo, "init", "-q")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "first commit")
	git(t, repo, "remote", "add", "origin", "git@github.com:j0nas/repo.git")
	write(t, filepath.Join(repo, "new.txt"), "x")
	write(t, filepath.Join(repo, "README.md"), "# changed\n")
	nested := f.project("code/repo-sub", nil)
	mkdir(t, filepath.Join(nested, "inner"))
	git(t, filepath.Join(nested, "inner"), "init", "-q") // a repo below the folder isn't the folder's

	b := f.board()
	g := b.card(t, "code/repo").Facts.Git
	if g == nil {
		t.Fatal("no git facts")
	}
	if g.Branch != "main" || g.Dirty != 2 || g.Upstream || g.Remote != "https://github.com/j0nas/repo" || g.Commits30d != 1 {
		t.Errorf("git = %+v", g)
	}
	if g.LastCommit == nil || g.LastCommit.Subject != "first commit" || len(g.Recent) != 1 {
		t.Errorf("commits = %+v %+v", g.LastCommit, g.Recent)
	}
	if w := b.card(t, "code/repo").Warnings; !slices.Equal(w, []string{"untracked", "uncommitted", "unpushed"}) {
		t.Errorf("warnings = %q", w)
	}
	if g := b.card(t, "code/repo-sub").Facts.Git; g != nil {
		t.Errorf("folder that isn't a work tree top got git facts: %+v", g)
	}
	if docs := b.card(t, "code/repo").Facts.Docs; !slices.Equal(docs, []string{"README.md"}) {
		t.Errorf("docs = %q", docs)
	}
}

// A category that is one repo: each project in it gets its own changes and
// commits, the repo's session log, and no card for the log's folder.
func TestCategoryRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	f := newFixture(t)
	one := f.project("mtg/one", map[string]string{"a.txt": "a"})
	f.project("mtg/two", map[string]string{"b.txt": "b"})
	top := filepath.Dir(one)
	git(t, top, "init", "-q")
	git(t, top, "add", ".")
	git(t, top, "commit", "-q", "-m", "both")
	write(t, filepath.Join(one, "c.txt"), "c")
	git(t, top, "add", "one")
	git(t, top, "commit", "-q", "-m", "only one")
	write(t, filepath.Join(one, "d.txt"), "d")
	write(t, filepath.Join(top, "llm-sessions", "INDEX.md"), "- 2026-11-04 [A title](2026-11-04-a.md): What happened.\n")
	write(t, filepath.Join(top, ".gitignore"), "llm-sessions/\n")

	b := f.board()
	g1, g2 := b.card(t, "mtg/one").Facts.Git, b.card(t, "mtg/two").Facts.Git
	if g1 == nil || g2 == nil {
		t.Fatalf("no git facts: %+v %+v", g1, g2)
	}
	if g1.Dirty != 1 || len(g1.Recent) != 2 || g1.Commits30d != 2 || g1.LastCommit.Subject != "only one" {
		t.Errorf("one = %+v", g1)
	}
	if g2.Dirty != 0 || len(g2.Recent) != 1 || g2.Commits30d != 1 || g2.LastCommit.Subject != "both" {
		t.Errorf("two = %+v", g2)
	}
	if l := b.card(t, "mtg/two").Facts.Log; l == nil || l.Entries != 1 {
		t.Errorf("log = %+v", l)
	}
	for _, c := range b.Projects {
		if c.ID == "mtg/llm-sessions" {
			t.Error("the session log got a card")
		}
	}
}

// One backlog at the top of a category that is a repo, for some of its folders.
func TestSharedBacklog(t *testing.T) {
	f := newFixture(t)
	engine := f.project("mtg/engine", nil)
	f.project("mtg/table", nil)
	f.track("mtg/cards", "cards", "status: idea\n", "")
	f.backlogIn(filepath.Join(f.root, "mtg"), "mtg", "mtg", "status: active\nfolders: [engine, table]\n", "Runs.\n", taskFile("MTG-1", "Go", "To Do", "", ""))
	b := f.board()
	var ids []string
	for _, c := range b.Projects {
		ids = append(ids, c.ID)
	}
	if !slices.Equal(ids, []string{"mtg/cards", "mtg/engine"}) {
		t.Fatalf("cards = %q", ids)
	}
	cd := b.card(t, "mtg/engine")
	if cd.Name != "mtg" || cd.Stands != "Runs." || cd.Next == nil || cd.Next.ID != "MTG-1" || cd.Facts.Path != engine || cd.Backlog != filepath.Join(f.root, "mtg") {
		t.Errorf("engine = %+v", cd)
	}
	a, _, _ := f.app(filepath.Join(f.root, "mtg", "table"))
	if p, err := a.find(f.config(), ""); err != nil || p.id != "mtg/engine" {
		t.Errorf("a covered folder is %q, %v", p.id, err)
	}
}

func TestBoardPayload(t *testing.T) {
	f := newFixture(t)
	f.track("code/a", "a", "status: active\nhidden: true\n", "")
	f.project("mtg/b", nil)
	write(t, filepath.Join(f.root, "board.html"), "not a project")
	mkdir(t, filepath.Join(f.root, "llm-sessions"))
	mkdir(t, filepath.Join(f.root, ".git"))
	b := f.board()
	if !slices.Equal(b.Categories, []string{"code", "mtg"}) {
		t.Errorf("categories = %q", b.Categories)
	}
	if len(b.Projects) != 2 || len(b.Statuses) != 7 || b.Statuses[0].ID != "active" {
		t.Fatalf("board = %+v", b)
	}
	// The project's age is its files' and its tasks', so this one, last changed 1 Oct, is stale.
	a := b.card(t, "code/a")
	if !a.Hidden || a.Untracked || !slices.Equal(a.Warnings, []string{"stale", "no-next"}) {
		t.Errorf("code/a = %+v", a)
	}
	if m := b.card(t, "mtg/b"); !m.Untracked || m.Status != "" || m.Name != "b" || !slices.Equal(m.Warnings, []string{"untracked"}) {
		t.Errorf("untracked card = %+v", m)
	}
	// Every list and map is present, so the UI never meets null.
	raw, err := json.Marshal(b.card(t, "mtg/b"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"tasks":[]`, `"notes":[]`, `"waiting_on":[]`, `"tags":[]`, `"links":{}`, `"related":[]`, `"docs":[]`, `"warnings":["untracked"]`, `"status":""`, `"untracked":true`, `"next":null`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("card JSON lacks %s: %s", want, raw)
		}
	}
}

func TestSetCommand(t *testing.T) {
	f := newFixture(t)
	dir := f.track("code/tool", "tool", "status: idea\ntags: [cli]\nkeep: me\nlinks:\n  live: https://x.example\n", "Old text.\n")
	mkdir(t, filepath.Join(dir, "src"))
	f.mustRun(filepath.Join(dir, "src"), "set", "--status", "active", "--stands", "Parser: half done.\n\n- [ ] not a task", "--tag", "go", "--tag", "-cli", "--link", "doc=HANDOFF.md", "--link", "live=", "--pin", "--name", "The tool")
	doc := read(t, filepath.Join(dir, "backlog", "docs", "Project.md"))
	want := "---\nid: doc-1\ntitle: Project\ncreated_date: '2026-10-01T10:00:00Z'\nstatus: active\ntags:\n  - go\nkeep: me\nlinks:\n  doc: HANDOFF.md\npinned: true\nupdated_date: '" + fixedNow.UTC().Format("2006-01-02T15:04:05Z") + "'\n---\nParser: half done.\n\n- [ ] not a task\n"
	if doc != want {
		t.Errorf("Project.md =\n%s\nwant\n%s", doc, want)
	}
	if !slices.Equal(f.calls, []string{"code/tool: config set projectName The tool"}) {
		t.Errorf("backlog calls = %q", f.calls)
	}

	f.project("home/new", nil)
	for _, args := range [][]string{
		{"set", "code/tool", "--status", "someday"},
		{"set", "code/tool", "--name", ""},
		{"set", "code/tool"},
		{"set", "code/tool", "--pin", "--unpin"},
		{"set", "code/tool", "--next", "write it"}, // a task now
		{"set", "home/new", "--status", "idea"},    // no backlog yet
		{"set", "nowhere/x", "--status", "idea"},
	} {
		if _, _, code := f.run(f.root, args...); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
	if got := read(t, filepath.Join(dir, "backlog", "docs", "Project.md")); got != want {
		t.Errorf("a refused set changed Project.md:\n%s", got)
	}
}

func TestInit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_DIR", "/nonexistent")
	f := newFixture(t)
	f.track("code/screw-loose", "screw", "status: idea\n", "")
	f.project("code/screw-sorting-game", nil)
	repo := f.project("code/site", map[string]string{"a.txt": "a"})
	git(t, repo, "init", "-q")

	f.mustRun(f.root, "init", "code/screw-sorting-game", "--status", "live", "--summary", "A game")
	cd := f.board().card(t, "code/screw-sorting-game")
	if cd.Status != "live" || cd.Summary != "A game" || cd.Prefix != "SSG" { // SCREW is taken
		t.Errorf("after init: %+v", cd)
	}
	if !strings.Contains(f.calls[0], "--no-git") {
		t.Errorf("a folder without git: %q", f.calls[0])
	}
	f.calls = nil
	f.mustRun(repo, "init", "--local", "--prefix", "web")
	if cd := f.board().card(t, "code/site"); cd.Status != "paused" || cd.Prefix != "WEB" || cd.Facts.Git.Dirty != 1 {
		t.Errorf("after init --local: %+v, git %+v", cd, cd.Facts.Git)
	}
	f.project("code/other", nil)
	for _, args := range [][]string{
		{"init", "code/site"},                      // tracked already
		{"init", "code/other", "--prefix", "web"},  // taken
		{"init", "code/other", "--prefix", "a1"},   // letters only
		{"init", "code/other", "--local"},          // not a repo
		{"init", "code/other", "--status", "nope"}, // checked before anything is made
	} {
		if _, _, code := f.run(f.root, args...); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
	if exists(filepath.Join(f.root, "code/other/backlog")) {
		t.Error("a refused init left a backlog")
	}
}

func TestNew(t *testing.T) {
	f := newFixture(t)
	f.track("home/shed", "shed", "status: idea\n", "")
	mkdir(t, filepath.Join(f.root, "garden")) // a category with nothing in it yet

	f.mustRun(f.root, "new", "garden/shed", "--name", "Garden shed", "--summary", "Tools")
	if cd := f.board().card(t, "garden/shed"); cd.Status != "idea" || cd.Name != "Garden shed" || cd.Summary != "Tools" || cd.Prefix != "GARDENSHED" { // SHED is taken
		t.Errorf("after new: %+v", cd)
	}
	f.mustRun(f.root, "new", "garden/2048", "--status", "active", "--prefix", "tiles")
	if cd := f.board().card(t, "garden/2048"); cd.Status != "active" || cd.Prefix != "TILES" {
		t.Errorf("after new with options: %+v", cd)
	}

	keep := filepath.Join(f.root, "home/shed/backlog/config.yml")
	for _, args := range [][]string{
		{"new"},
		{"new", "shed"},
		{"new", "home/shed"}, // there already
		{"new", "attic/shed"},
		{"new", "../shed"},
		{"new", "home/.."},
		{"new", "home/.hidden"},
		{"new", "home/backlog"},
		{"new", "home/a/b"},
		{"new", "home/lamp", "--status", "nope"},
		{"new", "home/lamp", "--prefix", "shed"},
	} {
		if _, _, code := f.run(f.root, args...); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
	if !exists(keep) {
		t.Error("a refused new removed an existing project")
	}
	for _, id := range []string{"home/lamp", "home/a", "attic", "../shed"} {
		if exists(filepath.Join(f.root, id)) {
			t.Errorf("a refused new left %s", id)
		}
	}
}

func TestValidate(t *testing.T) {
	f := newFixture(t)
	f.track("code/a", "same", "status: active\nsummary: '"+strings.Repeat("x", 121)+"'\n", "")
	f.track("code/b", "same", "status: someday\nrelated: [code/zzz, code/a]\n", "", "not a task\n")
	f.project("code/c", nil)
	out, _, code := f.run(f.root, "validate")
	if code == 0 {
		t.Error("validate passed broken backlogs")
	}
	for _, want := range []string{"code/a: summary is 121", `code/b: unknown status "someday"`, `related "code/zzz"`, "task prefix SAME is also code/a's", "code/b: can't read", "no backlog yet (project-board init): code/c", "2 projects, 3 errors, 2 warnings"} {
		if !strings.Contains(out, want) {
			t.Errorf("validate output lacks %q:\n%s", want, out)
		}
	}
	g := newFixture(t)
	g.track("code/a", "a", "status: active\n", "")
	if out, _, code := g.run(g.root, "validate"); code != 0 {
		t.Errorf("a valid backlog failed:\n%s", out)
	}
}

func TestListAndShow(t *testing.T) {
	f := newFixture(t)
	f.track("code/live-one", "live", "status: live\nsummary: Runs\n", "")
	f.track("code/old", "old", "status: done\n", "")
	f.track("home/fresh", "fresh", "status: paused\n", "Half built.\n",
		taskFile("FRESH-1", "Buy screws", "To Do", "due_date: '2026-11-21'\n", ""),
		taskFile("FRESH-2", "Paint", "To Do", "priority: low\n", "<!-- SECTION:QUESTIONS:BEGIN -->\n### Q1\n\nAsked 2026-10-03T10:00:00Z\n\n> Which colour?\n<!-- SECTION:QUESTIONS:END -->\n"),
		taskFile("FRESH-3", "Close this?", "To Do", "labels: [note]\n", ""))
	out := f.mustRun(f.root, "list")
	for _, want := range []string{"Paused (1)", "next: Buy screws", "1 note for Claude, 1 question for you, 1 due"} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "code/old") {
		t.Errorf("list shows a done project:\n%s", out)
	}
	if out := f.mustRun(f.root, "list", "--all"); !strings.Contains(out, "Done (1)") {
		t.Errorf("list --all:\n%s", out)
	}
	out = f.mustRun(filepath.Join(f.root, "home", "fresh"), "show")
	for _, want := range []string{"fresh (home/fresh)  paused", "Half built.", "FRESH-1  Buy screws  [due 2026-11-21]", "Q1: Which colour?", "FRESH-3", "claude --continue"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	if out := f.mustRun(f.root, "questions"); !strings.Contains(out, "Which colour?") {
		t.Errorf("questions:\n%s", out)
	}
	out = f.mustRun(f.root, "notes")
	if !strings.Contains(out, "FRESH-3") || !strings.Contains(out, "cd "+filepath.Join(f.root, "home", "fresh")) || !strings.Contains(out, "1 note on 1 project") {
		t.Errorf("notes:\n%s", out)
	}
	f.mustRun(f.root, "note", "home/fresh", "Close it?\nIt's old.")
	if want := "home/fresh: task create -l note -d Close it?\nIt's old. -- Close it?"; f.calls[len(f.calls)-1] != want {
		t.Errorf("note ran %q, want %q", f.calls[len(f.calls)-1], want)
	}
}

func TestNoteTitle(t *testing.T) {
	if got := noteTitle("Short one.\nMore"); got != "Short one." {
		t.Errorf("short = %q", got)
	}
	got := noteTitle(strings.Repeat("ord, ", 40))
	if n := len([]rune(got)); n > maxTitle+1 || !strings.HasSuffix(got, "ord…") {
		t.Errorf("long = %q (%d)", got, n)
	}
}

func TestHTTPAPI(t *testing.T) {
	f := newFixture(t)
	f.track("code/a", "a", "status: idea\n", "",
		taskFile("A-1", "Asks", "To Do", "", "<!-- SECTION:QUESTIONS:BEGIN -->\n### Q1\n\nAsked 2026-10-03T10:00:00Z\n\n> Which?\n<!-- SECTION:QUESTIONS:END -->\n"),
		taskFile("A-2", "Answered note", "Done", "labels: [note]\n", ""),
		taskFile("A-3", "Asked note", "To Do", "labels: [note]\n", "<!-- SECTION:QUESTIONS:BEGIN -->\n### Q3\n\nAsked 2026-10-03T10:00:00Z\n\n> Which?\n<!-- SECTION:QUESTIONS:END -->\n"))
	f.project("code/fresh", nil)
	a, _, _ := f.app(f.root)
	srv := newServer(a, 7777)
	do := func(method, target, body string, headers map[string]string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Host = "127.0.0.1:7777"
		for k, v := range headers {
			if k == "Host" {
				req.Host = v
			} else {
				req.Header.Set(k, v)
			}
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		var m map[string]any
		if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
				t.Fatalf("%s %s: bad JSON %q", method, target, rec.Body.String())
			}
		}
		return rec.Code, m
	}

	if code, _ := do("GET", "/", "", nil); code != 200 {
		t.Errorf("GET / = %d", code)
	}
	code, m := do("GET", "/api/board", "", nil)
	if code != 200 || len(m["projects"].([]any)) != 2 {
		t.Errorf("GET /api/board = %d %v", code, m)
	}

	own := map[string]string{"Origin": "http://127.0.0.1:7777", "Content-Type": "application/json"}
	code, m = do("POST", "/api/project?id=code/a", `{"status": "active", "stands": "Going", "tasks": [], "facts": {}}`, own)
	if code != 200 || m["status"] != "active" || m["stands"] != "Going" || m["facts"] == nil {
		t.Errorf("POST = %d %v", code, m)
	}
	code, m = do("POST", "/api/project?id=code/fresh", `{"status": "idea"}`, nil)
	if code != 200 || m["status"] != "idea" || m["untracked"] != false || m["name"] != "fresh" {
		t.Errorf("POST starting a backlog = %d %v", code, m)
	}

	code, m = do("POST", "/api/projects?id=code/lamp", `{"name": "lamp", "status": "active", "summary": "A lamp"}`, own)
	if code != 200 || m["id"] != "code/lamp" || m["status"] != "active" || m["summary"] != "A lamp" || m["untracked"] != false {
		t.Errorf("POST a new project = %d %v", code, m)
	}

	for body, want := range map[string]string{
		`{"op": "add", "text": " Buy\nscrews "}`:                          "task create -- Buy screws",
		`{"op": "note", "text": "Look here"}`:                             "task create -l note -d Look here -- Look here",
		`{"op": "start", "task": "a-1"}`:                                  "task edit A-1 -s In Progress",
		`{"op": "stop", "task": "A-1"}`:                                   "task edit A-1 -s To Do",
		`{"op": "done", "task": "A-1"}`:                                   "task edit A-1 -s Done",
		`{"op": "answer", "task": "A-1", "number": 1, "text": "The red"}`: "task answer --author @owner -- A-1 1 The red",
		`{"op": "reply", "task": "A-2", "text": "And that"}`:              "task edit A-2 -s To Do --comment And that --comment-author @owner",
		`{"op": "reply", "task": "A-3", "text": "Blue"}`:                  "task answer --author @owner -- A-3 3 Blue",
		`{"op": "clear", "task": "A-2"}`:                                  "task edit A-2 --remove-label note",
		`{"op": "archive", "task": "A-3"}`:                                "task archive A-3",
	} {
		f.calls = nil
		if code, m := do("POST", "/api/tasks?id=code/a", body, own); code != 200 || m["id"] != "code/a" {
			t.Errorf("%s = %d %v", body, code, m)
		}
		if !slices.Equal(f.calls, []string{"code/a: " + want}) {
			t.Errorf("%s ran %q, want %q", body, f.calls, want)
		}
	}

	f.calls = nil
	before := read(t, filepath.Join(f.root, "code/a/backlog/docs/Project.md"))
	bad := []struct {
		name, target, body string
		headers            map[string]string
		want               int
	}{
		{"bad status", "/api/project?id=code/a", `{"status": "nope"}`, nil, 400},
		{"good and bad", "/api/project?id=code/a", `{"summary": "x", "tags": "web"}`, nil, 400},
		{"unknown key", "/api/project?id=code/a", `{"colour": "red"}`, nil, 400},
		{"other id", "/api/project?id=code/a", `{"id": "code/b"}`, nil, 400},
		{"not an object", "/api/project?id=code/a", `[1]`, nil, 400},
		{"no id", "/api/project", `{}`, nil, 400},
		{"unknown project", "/api/project?id=code/zzz", `{"status": "idea"}`, nil, 404},
		{"path escape", "/api/project?id=../../etc", `{"status": "idea"}`, nil, 404},
		{"new over an old one", "/api/projects?id=code/a", `{"status": "idea"}`, nil, 400},
		{"new, bad status", "/api/projects?id=code/new", `{"status": "nope"}`, nil, 400},
		{"new outside the root", "/api/projects?id=../new", `{}`, nil, 400},
		{"new, foreign origin", "/api/projects?id=code/new", `{}`, map[string]string{"Origin": "http://evil.example"}, 403},
		{"foreign origin", "/api/project?id=code/a", `{"status": "done"}`, map[string]string{"Origin": "http://evil.example"}, 403},
		{"rebound host", "/api/project?id=code/a", `{"status": "done"}`, map[string]string{"Host": "evil.example:7777", "Origin": "http://evil.example:7777"}, 403},
		{"unknown op", "/api/tasks?id=code/a", `{"op": "burn", "task": "A-1"}`, nil, 400},
		{"unknown task", "/api/tasks?id=code/a", `{"op": "done", "task": "A-9"}`, nil, 400},
		{"empty add", "/api/tasks?id=code/a", `{"op": "add", "text": " "}`, nil, 400},
		{"not JSON", "/api/tasks?id=code/a", `op=add`, nil, 400},
	}
	for _, tc := range bad {
		code, m := do("POST", tc.target, tc.body, tc.headers)
		if code != tc.want || m["error"] == nil {
			t.Errorf("%s: %d %v, want %d with an error", tc.name, code, m, tc.want)
		}
	}
	if exists(filepath.Join(f.root, "code/new")) {
		t.Error("a refused new project left its folder")
	}
	f.calls = slices.DeleteFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, "code/new: ") })
	if len(f.calls) > 0 || read(t, filepath.Join(f.root, "code/a/backlog/docs/Project.md")) != before {
		t.Errorf("a refused POST changed something: %q", f.calls)
	}
	if code, _ := do("GET", "/api/board", "", map[string]string{"Host": "evil.example:7777"}); code != 403 {
		t.Errorf("GET with a foreign Host = %d", code)
	}
	if code, _ := do("DELETE", "/api/board", "", nil); code != 405 {
		t.Errorf("DELETE = %d", code)
	}
}

func TestHTMLSnapshotCommand(t *testing.T) {
	f := newFixture(t)
	f.project("code/a", nil)
	out := filepath.Join(t.TempDir(), "snap.html")
	f.mustRun(f.root, "html", "-o", out)
	page := read(t, out)
	if strings.Contains(page, placeholder) || !strings.Contains(page, `"id":"code/a"`) {
		t.Errorf("snapshot not filled:\n%.400s", page)
	}
	f.mustRun(f.root, "html")
	if _, err := os.Stat(filepath.Join(f.root, "board.html")); err != nil {
		t.Errorf("default output missing: %v", err)
	}
}

func TestDaysBetween(t *testing.T) {
	now := time.Date(2026, 11, 20, 8, 0, 0, 0, time.Local)
	for _, tc := range []struct {
		t    time.Time
		want int
	}{
		{time.Date(2026, 11, 20, 7, 0, 0, 0, time.Local), 0},
		{time.Date(2026, 11, 19, 23, 0, 0, 0, time.Local), 1},
		{time.Date(2026, 10, 20, 12, 0, 0, 0, time.Local), 31},
		{now.Add(time.Hour), 0},
	} {
		if got := daysBetween(tc.t, now); got != tc.want {
			t.Errorf("daysBetween(%v) = %d, want %d", tc.t, got, tc.want)
		}
	}
	for days, want := range map[int]string{0: "today", 3: "3d", 13: "13d", 35: "5w", 120: "4mo"} {
		if got := idle(&days); got != want {
			t.Errorf("idle(%d) = %s, want %s", days, got, want)
		}
	}
}

func TestNextStepPrefersBacklog(t *testing.T) {
	vault := &vaultFacts{NextAction: "old vault task"}
	if got := nextStep(&card{Next: &task{Title: "fresh"}, Facts: facts{Vault: vault}}); got != "fresh" {
		t.Errorf("the backlog should win, got %q", got)
	}
	if got := nextStep(&card{Facts: facts{Vault: vault}}); got != "old vault task" {
		t.Errorf("the vault's task should fill an empty next, got %q", got)
	}
	if got := nextStep(&card{}); got != "" {
		t.Errorf("no next anywhere, got %q", got)
	}
}

// With the real CLI, when it is installed: what it writes is what we read.
func TestRealBacklog(t *testing.T) {
	if _, err := runBacklog(t.TempDir(), "--version"); err != nil {
		t.Skip("backlog not installed")
	}
	f := newFixture(t)
	dir := f.project("home/shed", nil)
	a, _, errOut := f.app(dir)
	a.backlog = runBacklog
	do := func(args ...string) {
		t.Helper()
		if code := a.run(args); code != 0 {
			t.Fatalf("%v: %s", args, errOut)
		}
	}
	do("init", "--summary", "The shed: tools & paint", "--status", "active")
	do("new", "home/skur", "--name", "Skur: \"den blå\"")
	if cd := f.board().card(t, "home/skur"); cd.Name != "Skur: \"den blå\"" || cd.Status != "idea" || cd.Prefix != "SKUR" {
		t.Errorf("new with the real CLI: %+v", cd)
	}
	change := func(ch taskChange) {
		t.Helper()
		p, err := a.find(a.config(), "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.changeTask(p, ch); err != nil {
			t.Fatal(err)
		}
	}
	change(taskChange{Op: "note", Text: "- Is this still wanted?\nCheck the README, it's \"old\"."})
	change(taskChange{Op: "add", Text: "Paint: the door, a 'long' title that goes on past eighty characters so that it folds"})
	for _, args := range [][]string{
		{"task", "ask", "SHED-1", "Which README?", "--author", authorAgent},
		{"task", "ask", "SHED-2", "Which colour?"},
	} {
		if _, err := runBacklog(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	change(taskChange{Op: "answer", Task: "SHED-2", Number: 1, Text: "Red"})
	change(taskChange{Op: "start", Task: "SHED-2"})
	change(taskChange{Op: "reply", Task: "SHED-1", Text: "- The repo's"})
	if _, err := runBacklog(dir, "task", "edit", "SHED-1", "-s", "Done", "--final-summary", "Dropped it."); err != nil {
		t.Fatal(err)
	}
	cd := f.board().card(t, "home/shed")
	if cd.Summary != "The shed: tools & paint" || cd.Status != "active" || cd.Prefix != "SHED" || len(cd.Tasks) != 1 || len(cd.Notes) != 1 {
		t.Fatalf("card = %+v", cd)
	}
	if n := cd.Next; n == nil || n.Stage != stageDoing || !strings.HasPrefix(n.Title, "Paint: the door, a 'long'") || !strings.HasSuffix(n.Title, "it folds") || len(n.Questions) != 0 {
		t.Errorf("next = %+v", cd.Next)
	}
	n := cd.Notes[0]
	if noteState(n) != "answered" || n.Text != "- Is this still wanted?\nCheck the README, it's \"old\"." || len(n.Thread) != 3 || n.Thread[1].From != fromOwner || n.Thread[2].Text != "Dropped it." {
		t.Errorf("note = %+v", n)
	}
	change(taskChange{Op: "reply", Task: "SHED-1", Text: "--one more thing"})
	if n := f.board().card(t, "home/shed").Notes[0]; noteState(n) != "queued" || !slices.ContainsFunc(n.Thread, func(m message) bool { return m.From == fromOwner && m.Text == "--one more thing" }) { // all in one second here, so in no set order
		t.Errorf("after a follow-up: %+v", n)
	}
	change(taskChange{Op: "archive", Task: "SHED-1"})
	if n := f.board().card(t, "home/shed").Notes; len(n) != 0 {
		t.Errorf("archived note still on the card: %+v", n)
	}
	if out, _, code := f.run(f.root, "validate"); code != 0 {
		t.Errorf("validate:\n%s", out)
	}
}
