// Command project-board is a kanban board over every project folder under
// ~/Desktop/projects/<category>/<name>. For each project it shows what it is,
// which state it is in, where the work stands and the next task, plus facts
// scanned fresh from disk: git state, Claude Code sessions, the llm-sessions log
// and open tasks in the linked Obsidian note.
//
// It stores nothing itself. Each project tracks its work with Backlog.md, one
// Markdown file per task in <project>/backlog/tasks, and says what it is in
// backlog/docs/Project.md (project.go, tasks.go). The board reads those files
// and writes back to them. `serve` runs it on localhost from the embedded
// board.html; `html` writes a read-only snapshot with the data inlined.
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const usage = `project-board: a kanban board over ~/Desktop/projects/<category>/<name>.

Each project keeps its own state with Backlog.md, and the board only reads it:
tasks in <project>/backlog/tasks, and what the project is, its status and where
it stands in backlog/docs/Project.md. Git, Claude sessions, the llm-sessions log
and Obsidian tasks are scanned fresh every time.

  project-board [serve] [--port N] [--no-open]
                         serve the board on 127.0.0.1 (default port 7777) and
                         open it in the browser
  project-board list [--all]
                         the board as text, grouped by status; hidden, done and
                         dropped projects only with --all
  project-board show [ID|PATH]
                         one project's card as text
  project-board init [ID|PATH] [--name T] [--prefix P] [--local] [--folders A,B]
                     [any option of set]
                         start tracking a folder: a backlog, if it has none, and
                         its Project.md (status paused unless given). --prefix is
                         the task prefix, letters only and unique (default: from
                         the folder's name). --local keeps backlog/ out of git,
                         for a public repo or someone else's. --folders is for a
                         category that is one repo with one backlog (mtg): the
                         folders it covers, the project's own first
  project-board new CATEGORY/NAME [--prefix P] [any option of set]
                         make the folder of a new project and start tracking it
                         (status idea unless given), as the board's New project
                         button does
  project-board set [ID|PATH] [--status S] [--summary T] [--stands T] [--name T]
                    [--tag T] [--link NAME=URL] [--related ID]
                    [--pin|--unpin] [--hide|--unhide]
                         change Project.md. --stands is where the work stands.
                         --tag, --link and --related repeat; --tag -T and
                         --related -ID remove one, --link NAME= too
  project-board notes [--all] [--json]
                         what waits for Claude: notes left on cards, and answers
                         given on the board to questions on tasks; --all adds
                         the notes already answered
  project-board note [ID|PATH] TEXT
                         leave one, as the board's note box does
  project-board questions
                         every unanswered question on a task, in all projects
  project-board scan [--json]
                         print the scan; --json prints the /api/board payload
  project-board html [-o FILE]
                         write the static snapshot (default <root>/board.html)
  project-board validate check every backlog: Project.md, known statuses, unique
                         task prefixes, readable tasks

Tasks are changed with backlog, in the project's folder:

  backlog task create "Title" -d "Why" --priority high --due-date 2027-01-31
  backlog task edit ID -s "In Progress"      backlog task ask ID "Question?"
  backlog task edit ID -s Done --final-summary "What came of it"
  backlog task edit ID --comment "What came of the answer" --comment-author @claude

The board's next task is the first open one that nothing blocks: in progress
first, then by priority, due date and order. Labels it knows: waiting (for
something outside), deferred (not now), owner (Jonas's to do), note (a note for
Claude; answer it with Done and a final summary, or ask on it).

A link named vault, "Note.md#Heading", takes the vault note's open tasks from
that section only, for a note several projects share.

ID|PATH is an id (code/edh.land), a unique folder or project name (edh.land),
or a path; any path inside a project means that project. Without one it is the
project of the current folder.

Statuses, in column order: active, waiting, paused, idea, live, done, dropped.

Every command takes --root DIR (default $PROJECT_BOARD_ROOT, else
~/Desktop/projects). The vault is $PROJECT_BOARD_VAULT, else Jonas' vault in
iCloud; it is skipped when absent.
`

//go:embed board.html
var boardHTML []byte

// placeholder is where the snapshot inlines the board's JSON; the live board
// leaves it null and fetches /api/board.
const placeholder = `<script id="board-data" type="application/json">null</script>`

type app struct {
	stdout, stderr io.Writer
	getenv         func(string) string
	cwd            string
	now            func() time.Time
	openURL        func(string) error
	backlog        func(dir string, args ...string) (string, error)

	root string // --root
}

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "project-board:", err)
		os.Exit(1)
	}
	a := &app{stdout: os.Stdout, stderr: os.Stderr, getenv: os.Getenv, cwd: cwd, now: time.Now, openURL: openBrowser, backlog: runBacklog}
	os.Exit(a.run(os.Args[1:]))
}

func (a *app) run(args []string) int {
	args, err := a.leadingGlobals(args)
	cmd := "serve"
	if err == nil && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	if err == nil {
		switch cmd {
		case "serve":
			err = a.serve(args)
		case "list":
			err = a.list(args)
		case "show":
			err = a.show(args)
		case "set":
			err = a.set(args)
		case "scan":
			err = a.scan(args)
		case "html":
			err = a.html(args)
		case "validate":
			err = a.validate(args)
		case "init":
			err = a.init(args)
		case "new":
			err = a.newProject(args)
		case "notes":
			err = a.notes(args)
		case "note":
			err = a.note(args)
		case "questions":
			err = a.questions(args)
		case "help":
			fmt.Fprint(a.stdout, usage)
		default:
			err = fmt.Errorf("unknown command %q (see project-board --help)", cmd)
		}
	}
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(a.stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintln(a.stderr, "project-board:", err)
		return 1
	}
	return 0
}

// leadingGlobals takes --root given before the command.
func (a *app) leadingGlobals(args []string) ([]string, error) {
	for len(args) > 0 {
		name, val, hasVal := strings.Cut(strings.TrimLeft(args[0], "-"), "=")
		if !strings.HasPrefix(args[0], "-") || name != "root" {
			break
		}
		if !hasVal {
			if len(args) < 2 {
				return nil, fmt.Errorf("flag needs an argument: -%s", name)
			}
			val, args = args[1], args[1:]
		}
		args = args[1:]
		a.root = val
	}
	return args, nil
}

// flags makes a command's flag set with the global flag on it.
func (a *app) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.root, "root", a.root, "projects folder")
	return fs
}

// parse parses flags and positional arguments in any order.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, fmt.Errorf("%s: %w", fs.Name(), err)
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func noArgs(fs *flag.FlagSet, args []string) error {
	pos, err := parse(fs, args)
	if err == nil && len(pos) > 0 {
		err = fmt.Errorf("%s: unexpected argument %q", fs.Name(), pos[0])
	}
	return err
}

func (a *app) config() *config {
	home := a.getenv("HOME")
	c := &config{home: home, now: a.now()}
	c.root = firstOf(a.root, a.getenv("PROJECT_BOARD_ROOT"), filepath.Join(home, "Desktop", "projects"))
	c.root = a.abs(c.expandHome(c.root))
	c.vault = firstOf(a.getenv("PROJECT_BOARD_VAULT"), filepath.Join(home, "Library", "Mobile Documents", "iCloud~md~obsidian", "Documents", "Jonas' vault"))
	c.vault = a.abs(c.expandHome(c.vault))
	c.claudeDir = a.abs(c.expandHome(firstOf(a.getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude"))))
	return c
}

func (a *app) abs(p string) string {
	if !filepath.IsAbs(p) {
		p = filepath.Join(a.cwd, p)
	}
	return filepath.Clean(p)
}

func firstOf(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// find turns ID|PATH into a project: an id, a path (".", relative, absolute;
// anywhere inside a project), or a unique folder or project name. An empty arg
// is the current folder.
func (a *app) find(c *config, arg string) (place, error) {
	list, _, covered, err := c.places()
	if err != nil {
		return place{}, err
	}
	byID := func(id string) (place, bool) {
		if main, ok := covered[id]; ok {
			id = main
		}
		i := slices.IndexFunc(list, func(p place) bool { return p.id == id })
		if i < 0 {
			return place{}, false
		}
		return list[i], true
	}
	byPath := func(path string) (place, error) {
		id, err := a.pathID(c, path)
		if err != nil {
			return place{}, err
		}
		p, ok := byID(id)
		if !ok {
			return place{}, fmt.Errorf("no folder %s under %s", id, c.root)
		}
		return p, nil
	}
	if arg == "" {
		return byPath(a.cwd)
	}
	if p, ok := byID(arg); ok {
		return p, nil
	}
	if strings.HasPrefix(arg, ".") || strings.HasPrefix(arg, "~") || filepath.IsAbs(arg) {
		return byPath(c.expandHome(arg))
	}
	if !strings.Contains(arg, "/") {
		for _, same := range []func(a, b string) bool{func(a, b string) bool { return a == b }, strings.EqualFold} {
			var matches []place
			for _, p := range list {
				if same(filepath.Base(p.dir), arg) || p.tracked && same(readSettings(p.backlog()).name, arg) {
					matches = append(matches, p)
				}
			}
			if len(matches) == 1 {
				return matches[0], nil
			}
			if len(matches) > 1 {
				var ids []string
				for _, p := range matches {
					ids = append(ids, p.id)
				}
				return place{}, fmt.Errorf("%q matches several projects: %s", arg, strings.Join(ids, ", "))
			}
		}
	}
	if exists(a.abs(arg)) {
		return byPath(arg)
	}
	return place{}, fmt.Errorf("no project %q under %s", arg, c.root)
}

// findTracked is find for a command that needs the project's backlog.
func (a *app) findTracked(c *config, arg string) (place, error) {
	p, err := a.find(c, arg)
	if err == nil && !p.tracked {
		err = fmt.Errorf("%s isn't tracked yet: project-board init %s", p.id, shellQuote(p.id))
	}
	return p, err
}

// pathID maps any path inside <root>/<category>/<name> to that folder's id.
func (a *app) pathID(c *config, p string) (string, error) {
	p = a.abs(p)
	rel, ok := within(c.root, p)
	if !ok {
		rp, err1 := filepath.EvalSymlinks(p)
		rr, err2 := filepath.EvalSymlinks(c.root)
		if err1 == nil && err2 == nil {
			rel, ok = within(rr, rp)
		}
	}
	if !ok {
		return "", fmt.Errorf("%s isn't inside %s", p, c.root)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 {
		return "", fmt.Errorf("%s is a category folder, not a project: cd into a project or name one", p)
	}
	if skipName(parts[0]) || skipName(parts[1]) {
		return "", fmt.Errorf("%s isn't a project folder", p)
	}
	return parts[0] + "/" + parts[1], nil
}

// within returns p relative to root when p is strictly inside it.
func within(root, p string) (string, bool) {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

func (a *app) list(args []string) error {
	fs := a.flags("list")
	all := fs.Bool("all", false, "include hidden, done and dropped")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	b, err := a.config().buildBoard()
	if err != nil {
		return err
	}
	type column struct {
		id, label string
		cards     []*card
	}
	cols := []*column{{id: "", label: "Inbox"}}
	for _, s := range statuses {
		cols = append(cols, &column{id: s.ID, label: s.Label})
	}
	hiddenCount := 0
	for _, cd := range b.Projects {
		show := *all || !(cd.Hidden || cd.Status == "done" || cd.Status == "dropped")
		if !show {
			hiddenCount++
			continue
		}
		i := slices.IndexFunc(cols, func(c *column) bool { return c.id == cd.Status })
		if i < 0 {
			cols = append(cols, &column{id: cd.Status, label: cd.Status + " (unknown status)"})
			i = len(cols) - 1
		}
		cols[i].cards = append(cols[i].cards, cd)
	}
	width := 0
	for _, col := range cols {
		for _, cd := range col.cards {
			width = max(width, min(utf8.RuneCountInString(cd.ID), 34))
		}
	}
	first := true
	for _, col := range cols {
		if len(col.cards) == 0 {
			continue
		}
		sortCards(col.cards)
		if !first {
			fmt.Fprintln(a.stdout)
		}
		first = false
		fmt.Fprintf(a.stdout, "%s (%d)\n", col.label, len(col.cards))
		for _, cd := range col.cards {
			mark := " "
			if cd.Pinned {
				mark = "*"
			}
			text := cd.Summary
			if text == "" && !cd.Untracked {
				text = cd.Name
			}
			line := fmt.Sprintf(" %s %-*s  %-5s  %s", mark, width, cd.ID, idle(cd.Facts.DaysIdle), text)
			if cd.Hidden {
				line += " (hidden)"
			}
			w := slices.DeleteFunc(slices.Clone(cd.Warnings), func(s string) bool { return s == "untracked" })
			if n := queued(cd.Notes); n > 0 {
				w = append(w, pluralize(n, "note")+" for Claude")
			}
			if n := len(answered(cd.Tasks)); n > 0 {
				w = append(w, pluralize(n, "answered task")+" for Claude")
			}
			if n := cd.Counts.Questions; n > 0 {
				w = append(w, pluralize(n, "question")+" for you")
			}
			if n := cd.Counts.Due; n > 0 {
				w = append(w, fmt.Sprintf("%d due", n))
			}
			if len(w) > 0 {
				line += "  [" + strings.Join(w, ", ") + "]"
			}
			fmt.Fprintln(a.stdout, strings.TrimRight(line, " "))
			if next := nextStep(cd); next != "" {
				fmt.Fprintf(a.stdout, "   %*s  next: %s\n", width+7, "", next)
			}
		}
	}
	if hiddenCount > 0 {
		fmt.Fprintf(a.stdout, "\n%d hidden, done or dropped (--all shows them)\n", hiddenCount)
	}
	return nil
}

// sortCards orders a column as the board does: pinned first, then by last
// activity, newest first.
func sortCards(cards []*card) {
	slices.SortStableFunc(cards, func(x, y *card) int {
		if x.Pinned != y.Pinned {
			if x.Pinned {
				return -1
			}
			return 1
		}
		if c := y.Facts.last.Compare(x.Facts.last); c != 0 {
			return c
		}
		return strings.Compare(x.ID, y.ID)
	})
}

// nextStep is what the board shows as next: the backlog's next task, else the
// vault note's first open one.
func nextStep(cd *card) string {
	if cd.Next != nil {
		return cd.Next.Title
	}
	if v := cd.Facts.Vault; v != nil {
		return v.NextAction
	}
	return ""
}

// idle is the board's idle badge: today, 3d, 5w, 4mo.
func idle(days *int) string {
	switch {
	case days == nil:
		return "?"
	case *days == 0:
		return "today"
	case *days < 14:
		return fmt.Sprintf("%dd", *days)
	case *days < 60:
		return fmt.Sprintf("%dw", *days/7)
	default:
		return fmt.Sprintf("%dmo", *days/30)
	}
}

func (a *app) show(args []string) error {
	fs := a.flags("show")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("show: unexpected argument %q", pos[1])
	}
	c := a.config()
	p, err := a.find(c, firstOf(pos...))
	if err != nil {
		return err
	}
	b, err := c.buildBoard(p.id)
	if err != nil {
		return err
	}
	if len(b.Projects) == 0 {
		return fmt.Errorf("no project %s", p.id)
	}
	printCard(a.stdout, b.Projects[0])
	return nil
}

var warningText = map[string]string{
	"untracked":   "no backlog yet (project-board init)",
	"uncommitted": "uncommitted changes",
	"unpushed":    "commits not pushed",
	"stale":       "active but untouched for over 3 weeks",
	"no-next":     "no task ready to start",
}

func printCard(w io.Writer, cd *card) {
	f := cd.Facts
	st := cd.Status
	if cd.Untracked {
		st = "untracked"
	}
	head := fmt.Sprintf("%s (%s)  %s", cd.Name, cd.ID, st)
	if cd.Pinned {
		head += ", pinned"
	}
	if cd.Hidden {
		head += ", hidden"
	}
	fmt.Fprintln(w, head)
	if cd.Summary != "" {
		fmt.Fprintln(w, cd.Summary)
	}
	fmt.Fprintln(w)
	field := func(label, v string) {
		if v != "" {
			fmt.Fprintf(w, "%-15s%s\n", label+":", v)
		}
	}
	field("stands", strings.ReplaceAll(cd.Stands, "\n", "\n"+strings.Repeat(" ", 15)))
	field("next", nextStep(cd))
	field("waiting on", strings.Join(cd.WaitingOn, "; "))
	if !cd.Untracked {
		field("tasks", fmt.Sprintf("%d to do, %d in progress, %d done", cd.Counts.Todo, cd.Counts.Doing, cd.Counts.Done))
		for i, t := range cd.Tasks {
			if i == maxShown {
				fmt.Fprintf(w, "  … %d more: cd %s && backlog task list --plain\n", len(cd.Tasks)-i, shellQuote(cd.Backlog))
				break
			}
			printTask(w, t)
		}
	}
	field("tags", strings.Join(cd.Tags, ", "))
	if len(cd.Links) > 0 {
		keys := make([]string, 0, len(cd.Links))
		for k := range cd.Links {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		fmt.Fprintln(w, "links:")
		for _, k := range keys {
			fmt.Fprintf(w, "  %-8s %s\n", k, cd.Links[k])
		}
	}
	field("related", strings.Join(cd.Related, ", "))
	field("updated", cd.Updated)
	if len(cd.Notes) > 0 {
		fmt.Fprintln(w, "notes for Claude:")
		for _, t := range cd.Notes {
			printNote(w, t, "  ")
		}
	}
	fmt.Fprintln(w)

	field("path", f.Path)
	if f.LastActivity != "" {
		field("last activity", fmt.Sprintf("%s (%s)", shortTime(f.LastActivity), idle(f.DaysIdle)))
	}
	if g := f.Git; g != nil {
		desc := fmt.Sprintf("%s, %d changed, %d ahead, %d behind", g.Branch, g.Dirty, g.Ahead, g.Behind)
		if !g.Upstream {
			desc += ", no upstream"
		}
		desc += fmt.Sprintf(", %d commits in 30 days", g.Commits30d)
		field("git", desc)
		field("remote", g.Remote)
		for _, c := range g.Recent {
			fmt.Fprintf(w, "  %s  %s\n", shortTime(c.Date), c.Subject)
		}
	}
	field("docs", strings.Join(f.Docs, ", "))
	if l := f.Log; l != nil {
		field("session log", fmt.Sprintf("%d entries", l.Entries))
		for _, e := range l.Recent {
			fmt.Fprintf(w, "  %s  %s\n", e.Date, e.Title)
		}
		if len(l.Open) > 0 {
			fmt.Fprintln(w, "  open in the latest session:")
			for _, o := range l.Open {
				fmt.Fprintf(w, "  - %s\n", o)
			}
		}
	}
	if cl := f.Claude; cl != nil && cl.Sessions > 0 {
		desc := fmt.Sprintf("%d sessions, last %s", cl.Sessions, shortTime(cl.Last))
		if cl.Memory {
			desc += ", has memory"
		}
		field("claude", desc)
	}
	if v := f.Vault; v != nil {
		note := v.Note
		if v.Heading != "" {
			note += " # " + v.Heading
		}
		field("vault", note)
		for _, t := range v.OpenTasks {
			fmt.Fprintf(w, "  [ ] %s\n", t)
		}
	}
	if len(cd.Warnings) > 0 {
		var ws []string
		for _, x := range cd.Warnings {
			ws = append(ws, firstOf(warningText[x], x))
		}
		field("warnings", strings.Join(ws, "; "))
	}
	field("resume", fmt.Sprintf("cd %s && claude --continue", shellQuote(f.Path)))
}

func shortTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.In(time.Local).Format("2006-01-02 15:04")
}

func shellQuote(s string) string {
	if strings.IndexFunc(s, func(r rune) bool {
		return !(r == '/' || r == '.' || r == '-' || r == '_' || r == '~' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// listFlag collects a repeated string flag.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ", ") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

// fieldFlags are the flags of set, init and new that change Project.md.
type fieldFlags struct {
	fs                       *flag.FlagSet
	str                      map[string]*string
	tags, links, related     listFlag
	pin, unpin, hide, unhide *bool
}

func newFieldFlags(fs *flag.FlagSet) *fieldFlags {
	ff := &fieldFlags{fs: fs, str: map[string]*string{}}
	for _, name := range []string{"status", "summary", "stands", "name"} {
		ff.str[name] = fs.String(name, "", name)
	}
	fs.Var(&ff.tags, "tag", "add a tag (-T removes it)")
	fs.Var(&ff.links, "link", "NAME=URL")
	fs.Var(&ff.related, "related", "a project's id (-ID removes it)")
	ff.pin, ff.unpin = fs.Bool("pin", false, ""), fs.Bool("unpin", false, "")
	ff.hide, ff.unhide = fs.Bool("hide", false, ""), fs.Bool("unhide", false, "")
	return ff
}

// patch turns the flags given into a patch of p, whose Project.md exists.
func (ff *fieldFlags) patch(p place) (map[string]json.RawMessage, error) {
	if *ff.pin && *ff.unpin || *ff.hide && *ff.unhide {
		return nil, errors.New("--pin/--unpin and --hide/--unhide each take one side")
	}
	pr, err := p.read()
	if err != nil {
		return nil, err
	}
	out := map[string]json.RawMessage{}
	put := func(k string, v any) { out[k], _ = json.Marshal(v) }
	edit := func(list, changes []string) []string {
		list = slices.Clone(list)
		for _, v := range changes {
			if rm, ok := strings.CutPrefix(v, "-"); ok {
				list = slices.DeleteFunc(list, func(x string) bool { return x == rm })
			} else {
				list = append(list, v)
			}
		}
		return list
	}
	ff.fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "status", "summary", "stands", "name":
			put(f.Name, *ff.str[f.Name])
		case "tag":
			put("tags", edit(pr.Tags, ff.tags))
		case "related":
			put("related", edit(pr.Related, ff.related))
		case "link":
			for _, l := range ff.links {
				name, url, ok := strings.Cut(l, "=")
				if !ok || name == "" {
					err = fmt.Errorf("--link %q: give NAME=URL", l)
				}
				pr.Links[name] = url
			}
			put("links", pr.Links)
		case "pin", "unpin":
			put("pinned", *ff.pin)
		case "hide", "unhide":
			put("hidden", *ff.hide)
		}
	})
	return out, err
}

func (a *app) set(args []string) error {
	fs := a.flags("set")
	ff := newFieldFlags(fs)
	pos, err := parse(fs, args)
	if err != nil {
		if strings.Contains(err.Error(), "-next") || strings.Contains(err.Error(), "-loop") || strings.Contains(err.Error(), "-blocked-on") {
			return errors.New("set: next steps and open loops are tasks now: cd <project> && backlog task create \"Title\" (label waiting for something outside)")
		}
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("set: unexpected argument %q (quote text values)", pos[1])
	}
	c := a.config()
	p, err := a.findTracked(c, firstOf(pos...))
	if err != nil {
		return err
	}
	return a.apply(c, p, ff, "updated")
}

func (a *app) apply(c *config, p place, ff *fieldFlags, verb string) error {
	patch, err := ff.patch(p)
	if err != nil {
		return err
	}
	if len(patch) == 0 && verb == "updated" {
		return errors.New("set: nothing to change (see project-board --help)")
	}
	if len(patch) > 0 {
		if err := a.patch(p, patch, c.now); err != nil {
			return err
		}
	}
	if n := utf8.RuneCountInString(*ff.str["summary"]); n > maxSummary {
		fmt.Fprintf(a.stderr, "project-board: warning: summary is %d characters (limit %d)\n", n, maxSummary)
	}
	fmt.Fprintf(a.stdout, "%s %s: %s\n", verb, p.id, strings.Join(sortedKeys(patch), ", "))
	return nil
}

func (a *app) init(args []string) error {
	fs := a.flags("init")
	ff := newFieldFlags(fs)
	prefix := fs.String("prefix", "", "task prefix")
	local := fs.Bool("local", false, "keep backlog/ out of git")
	folders := fs.String("folders", "", "folders the category's backlog covers")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("init: unexpected argument %q (quote text values)", pos[1])
	}
	if s := *ff.str["status"]; s != "" && !knownStatus(s) {
		return fmt.Errorf("unknown status %q: use one of %s", s, strings.Join(statusIDs(), ", "))
	}
	c := a.config()
	p, err := a.find(c, firstOf(pos...))
	if err != nil {
		return err
	}
	o := initOptions{name: *ff.str["name"], prefix: *prefix, local: *local}
	if *folders != "" {
		o.folders = cleanList(strings.Split(*folders, ","))
		if o.folders[0] != filepath.Base(p.dir) {
			return fmt.Errorf("init: --folders starts with the project's own folder, %s", filepath.Base(p.dir))
		}
	}
	if err := a.initProject(c, p, o); err != nil {
		return err
	}
	if p, err = a.findTracked(c, p.id); err != nil {
		return err
	}
	if err := a.apply(c, p, ff, "tracking"); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "tasks %s-1 and up in %s\n", readSettings(p.backlog()).prefix, p.backlog("tasks"))
	if remote, err := gitOut(p.home, "config", "--get", "remote.origin.url"); err == nil && remote != "" && !*local {
		fmt.Fprintf(a.stdout, "backlog/ will be committed with the repo (%s); if that is public or not yours, add /backlog/ to .git/info/exclude\n", httpsRemote(remote))
	}
	return nil
}

// newProject is `new CATEGORY/NAME`.
func (a *app) newProject(args []string) error {
	fs := a.flags("new")
	ff := newFieldFlags(fs)
	prefix := fs.String("prefix", "", "task prefix")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("new: give CATEGORY/NAME, and quote text values")
	}
	c := a.config()
	id := pos[0]
	return a.create(c, id, initOptions{name: *ff.str["name"], prefix: *prefix}, func(p place) error {
		if err := a.apply(c, p, ff, "created"); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "tasks %s-1 and up in %s\n", readSettings(p.backlog()).prefix, p.backlog("tasks"))
		return nil
	})
}

const maxShown = 15 // tasks show prints

func printTask(w io.Writer, t *task) {
	mark := " "
	if t.Stage == stageDoing {
		mark = "▸"
	}
	var extra []string
	if t.Priority != "" {
		extra = append(extra, t.Priority)
	}
	extra = append(extra, t.Labels...)
	if t.Due != "" {
		extra = append(extra, "due "+t.Due)
	}
	if len(t.BlockedBy) > 0 {
		extra = append(extra, "after "+strings.Join(t.BlockedBy, ", "))
	}
	line := fmt.Sprintf("  %s %s  %s", mark, t.ID, t.Title)
	if len(extra) > 0 {
		line += "  [" + strings.Join(extra, ", ") + "]"
	}
	fmt.Fprintln(w, line)
	for _, q := range t.Questions {
		fmt.Fprintf(w, "      Q%d: %s\n", q.N, strings.ReplaceAll(q.Text, "\n", "\n          "))
	}
}

// noteState is queued (waiting for Claude), asked (for Jonas) or answered.
func noteState(t *task) string {
	switch {
	case t.Stage == stageDone:
		return "answered"
	case t.asked():
		return "asked"
	}
	return "queued"
}

func queued(notes []*task) int {
	n := 0
	for _, t := range notes {
		if noteState(t) == "queued" {
			n++
		}
	}
	return n
}

// answered is the tasks with an answer Claude hasn't taken up.
func answered(tasks []*task) []*task {
	return slices.DeleteFunc(slices.Clone(tasks), func(t *task) bool { return len(t.Answered) == 0 })
}

func printAnswers(w io.Writer, t *task, indent string) {
	fmt.Fprintf(w, "%s%s  %s  you answered\n", indent, t.ID, t.Title)
	for _, q := range t.Answered {
		fmt.Fprintf(w, "%s  Q%d: %s\n", indent, q.N, strings.ReplaceAll(q.Text, "\n", "\n"+indent+"    "))
		fmt.Fprintf(w, "%s  You, %s: %s\n", indent, shortTime(q.AnsweredAt), strings.ReplaceAll(q.Answer, "\n", "\n"+indent+"    "))
	}
}

func printNote(w io.Writer, t *task, indent string) {
	fmt.Fprintf(w, "%s%s  %s  %s\n", indent, t.ID, shortTime(t.Created), noteState(t))
	for _, line := range strings.Split(firstOf(t.Text, t.Title), "\n") {
		fmt.Fprintf(w, "%s  > %s\n", indent, line)
	}
	for _, m := range t.Thread {
		who := "You"
		if m.From == fromAgent {
			who = "Claude"
		}
		fmt.Fprintf(w, "%s  %s, %s: %s\n", indent, who, shortTime(m.At), strings.ReplaceAll(m.Text, "\n", "\n"+indent+"    "))
	}
}

// notes lists what waits for Claude: notes, and answers on tasks. With --all it
// adds the notes already answered.
func (a *app) notes(args []string) error {
	fs := a.flags("notes")
	all := fs.Bool("all", false, "answered notes too")
	asJSON := fs.Bool("json", false, "JSON")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	b, err := a.config().buildBoard()
	if err != nil {
		return err
	}
	type entry struct {
		Project string  `json:"project"`
		Name    string  `json:"name"`
		Status  string  `json:"status"`
		Path    string  `json:"path"`
		Backlog string  `json:"backlog"`
		Notes   []*task `json:"notes"`
		Tasks   []*task `json:"tasks"` // answered on the board
	}
	out := []entry{}
	total, tasks := 0, 0
	for _, cd := range b.Projects {
		list := slices.DeleteFunc(slices.Clone(cd.Notes), func(t *task) bool { return !*all && noteState(t) == "answered" })
		told := answered(cd.Tasks)
		if len(list)+len(told) > 0 {
			total += len(list)
			tasks += len(told)
			out = append(out, entry{cd.ID, cd.Name, cd.Status, cd.Facts.Path, cd.Backlog, list, told})
		}
	}
	if *asJSON {
		enc := json.NewEncoder(a.stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	if len(out) == 0 {
		fmt.Fprintln(a.stdout, "No notes or answers waiting.")
		return nil
	}
	for _, e := range out {
		fmt.Fprintf(a.stdout, "%s (%s)  %s\n  cd %s\n", e.Name, e.Project, e.Status, shellQuote(e.Backlog))
		for _, t := range e.Notes {
			printNote(a.stdout, t, "  ")
		}
		for _, t := range e.Tasks {
			printAnswers(a.stdout, t, "  ")
		}
		fmt.Fprintln(a.stdout)
	}
	var sum []string
	if total > 0 {
		sum = append(sum, pluralize(total, "note"))
	}
	if tasks > 0 {
		sum = append(sum, pluralize(tasks, "answered task"))
	}
	fmt.Fprintf(a.stdout, "%s on %s\n", strings.Join(sum, " and "), pluralize(len(out), "project"))
	return nil
}

// note leaves one: `note [ID|PATH] TEXT`.
func (a *app) note(args []string) error {
	fs := a.flags("note")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || len(pos) > 2 {
		return errors.New("note: give [ID|PATH] and the text, quoted")
	}
	target := ""
	if len(pos) == 2 {
		target = pos[0]
	}
	p, err := a.findTracked(a.config(), target)
	if err != nil {
		return err
	}
	out, err := a.changeTask(p, taskChange{Op: "note", Text: pos[len(pos)-1]})
	if err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "%s: %s\n", p.id, out)
	return nil
}

func (a *app) questions(args []string) error {
	if err := noArgs(a.flags("questions"), args); err != nil {
		return err
	}
	b, err := a.config().buildBoard()
	if err != nil {
		return err
	}
	n := 0
	for _, cd := range b.Projects {
		for _, t := range append(slices.Clone(cd.Notes), cd.Tasks...) {
			if t.Stage == stageDone || len(t.Questions) == 0 {
				continue
			}
			n += len(t.Questions)
			fmt.Fprintf(a.stdout, "%s (%s)\n", cd.Name, cd.ID)
			printTask(a.stdout, t)
		}
	}
	if n == 0 {
		fmt.Fprintln(a.stdout, "No open questions.")
	}
	return nil
}

func pluralize(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func (a *app) scan(args []string) error {
	fs := a.flags("scan")
	asJSON := fs.Bool("json", false, "print the /api/board payload")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	start := time.Now()
	b, err := a.config().buildBoard()
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(b)
	}
	for _, cd := range b.Projects {
		st := cd.Status
		if cd.Untracked {
			st = "-"
		}
		g := ""
		if cd.Facts.Git != nil {
			g = fmt.Sprintf("git %s %d±", cd.Facts.Git.Branch, cd.Facts.Git.Dirty)
		}
		fmt.Fprintf(a.stdout, "%-36s %-8s %-6s %-24s %s\n", cd.ID, st, idle(cd.Facts.DaysIdle), g, strings.Join(cd.Warnings, ","))
	}
	fmt.Fprintf(a.stderr, "scanned %d projects in %.1fs\n", len(b.Projects), time.Since(start).Seconds())
	return nil
}

func (a *app) html(args []string) error {
	fs := a.flags("html")
	out := fs.String("o", "", "output file (default <root>/board.html)")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	c := a.config()
	b, err := c.buildBoard()
	if err != nil {
		return err
	}
	page, err := snapshot(boardHTML, b)
	if err != nil {
		return err
	}
	path := filepath.Join(c.root, "board.html")
	if *out != "" {
		path = a.abs(*out)
	}
	if err := writeAtomic(path, page); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "wrote %s (%d projects)\n", path, len(b.Projects))
	return nil
}

// snapshot inlines the board's JSON into the page's placeholder. json.Marshal
// escapes <, > and & (as \u003c and so on), so no string in the data can close
// the script element.
func snapshot(tmpl []byte, b *board) ([]byte, error) {
	if n := strings.Count(string(tmpl), placeholder); n != 1 {
		return nil, fmt.Errorf("board.html has %d copies of the snapshot placeholder %s, want 1", n, placeholder)
	}
	data, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	filled := strings.Replace(placeholder, ">null<", ">"+string(data)+"<", 1)
	return []byte(strings.Replace(string(tmpl), placeholder, filled, 1)), nil
}

func (a *app) validate(args []string) error {
	if err := noArgs(a.flags("validate"), args); err != nil {
		return err
	}
	c := a.config()
	errs, warns, untracked, tracked, err := c.validateProjects()
	if err != nil {
		return err
	}
	for _, e := range errs {
		fmt.Fprintln(a.stdout, "error:", e)
	}
	for _, w := range warns {
		fmt.Fprintln(a.stdout, "warning:", w)
	}
	if len(untracked) > 0 {
		fmt.Fprintf(a.stdout, "no backlog yet (project-board init): %s\n", strings.Join(untracked, ", "))
	}
	fmt.Fprintf(a.stdout, "%s: %d projects, %d errors, %d warnings\n", c.root, tracked, len(errs), len(warns))
	if len(errs) > 0 {
		return fmt.Errorf("%d errors", len(errs))
	}
	return nil
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "linux":
		return exec.Command("xdg-open", url).Start()
	}
	return nil
}
