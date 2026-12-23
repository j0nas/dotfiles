package main

// A project is on the board because it has a Backlog.md backlog
// (<project>/backlog) with a document backlog/docs/Project.md. That document's
// frontmatter holds what no task says: the project's status, summary, tags and
// links; its body says where the work stands. The project's name is the
// backlog's own project_name. Nothing about a project is kept anywhere else.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// status is one column of the board, in column order.
type status struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
}

var statuses = []status{
	{"active", "Active", "being worked on now (touched in the last ~3 weeks, unfinished)"},
	{"waiting", "Waiting", "blocked on something outside your control: parts in the mail, a person, a decision"},
	{"paused", "Paused", "started, unfinished, parked: where you left off and the next task matter most here"},
	{"idea", "Ideas", "researched or planned, nothing real built yet"},
	{"live", "Live", "shipped and in use or running; only upkeep left"},
	{"done", "Done", "finished one-off, nothing left"},
	{"dropped", "Dropped", "abandoned, deprecated, to decommission"},
}

func knownStatus(s string) bool {
	return slices.ContainsFunc(statuses, func(st status) bool { return st.ID == s })
}

func statusIDs() []string {
	ids := make([]string, len(statuses))
	for i, s := range statuses {
		ids[i] = s.ID
	}
	return ids
}

const maxSummary = 120

const (
	backlogDir = "backlog"
	projectDoc = "docs/Project.md" // in the backlog folder
)

// place is a project folder and where its backlog is.
type place struct {
	id      string
	dir     string // the project's folder
	home    string // the folder holding backlog/: dir, or its category's repo
	tracked bool   // has a Project.md
}

func (p place) backlog(parts ...string) string {
	return filepath.Join(append([]string{p.home, backlogDir}, parts...)...)
}

// places lists every project folder, <root>/<category>/<name>, and the
// categories. A category can itself be a repo with one backlog for several of
// its folders (mtg): its Project.md names them in `folders`, the first of which
// is the project's id and the rest get no card of their own.
func (c *config) places() (list []place, categories []string, covered map[string]string, err error) {
	covered = map[string]string{}
	cats, err := os.ReadDir(c.root)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, cat := range cats {
		if !isDir(c.root, cat) || skipName(cat.Name()) {
			continue
		}
		categories = append(categories, cat.Name())
		dir := filepath.Join(c.root, cat.Name())
		var shared []string
		if f, err := readProjectDoc(filepath.Join(dir, backlogDir)); err == nil {
			shared = f.list("folders")
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !isDir(dir, e) || skipName(e.Name()) {
				continue
			}
			p := place{id: cat.Name() + "/" + e.Name(), dir: filepath.Join(dir, e.Name())}
			p.home = p.dir
			if i := slices.Index(shared, e.Name()); i > 0 {
				covered[p.id] = cat.Name() + "/" + shared[0]
				continue
			} else if i == 0 {
				p.home = dir
			}
			_, err := os.Stat(p.backlog(projectDoc))
			p.tracked = err == nil
			list = append(list, p)
		}
	}
	return list, categories, covered, nil
}

// skipName reports folders that are never a project or a category.
func skipName(name string) bool {
	return strings.HasPrefix(name, ".") || name == "llm-sessions" || name == backlogDir
}

func readProjectDoc(backlog string) (front, error) {
	b, err := os.ReadFile(filepath.Join(backlog, projectDoc))
	if err != nil {
		return front{}, err
	}
	f, ok := parseFront(b)
	if !ok {
		return front{}, fmt.Errorf("%s has no frontmatter", filepath.Join(backlog, projectDoc))
	}
	return f, nil
}

// settings are the lines of backlog/config.yml the board uses.
type settings struct {
	name, prefix string
	statuses     []string // To Do first, Done last
}

func readSettings(backlog string) settings {
	s := settings{statuses: []string{"To Do", "In Progress", "Done"}}
	b, err := os.ReadFile(filepath.Join(backlog, "config.yml"))
	if err != nil {
		return s
	}
	f, _ := parseFront([]byte("---\n" + strings.TrimRight(string(b), "\n") + "\n---\n"))
	s.name, s.prefix = f.str("project_name"), strings.ToUpper(f.str("task_prefix"))
	if l := f.list("statuses"); len(l) >= 2 {
		s.statuses = l
	}
	return s
}

// project is Project.md, with the name from config.yml.
type project struct {
	Name    string
	Status  string
	Summary string
	Stands  string // the body
	Tags    []string
	Links   map[string]string
	Related []string
	Hidden  bool
	Pinned  bool
	Updated string
}

func (p place) read() (*project, error) {
	f, err := readProjectDoc(p.backlog())
	if err != nil {
		return nil, err
	}
	return &project{
		Name:    firstOf(readSettings(p.backlog()).name, filepath.Base(p.dir)),
		Status:  f.str("status"),
		Summary: f.str("summary"),
		Stands:  strings.TrimSpace(f.body),
		Tags:    f.list("tags"),
		Links:   f.dict("links"),
		Related: f.list("related"),
		Hidden:  f.flag("hidden"),
		Pinned:  f.flag("pinned"),
		Updated: firstOf(f.str("updated_date"), f.str("created_date")),
	}, nil
}

// patchable lists the fields POST /api/project and set may change; the read-only
// ones may come along when a client sends back a whole card, and are ignored.
var (
	patchable = []string{"name", "status", "summary", "stands", "tags", "links", "related", "hidden", "pinned"}
	readOnly  = []string{"updated", "untracked", "facts", "warnings", "tasks", "notes", "counts", "next", "waiting_on", "prefix", "backlog"}
)

// patch changes fields of Project.md. A null value clears a field. Every value
// is checked before anything is written.
func (a *app) patch(p place, patch map[string]json.RawMessage, now time.Time) error {
	f, err := readProjectDoc(p.backlog())
	if err != nil {
		return err
	}
	name := ""
	for _, k := range sortedKeys(patch) {
		raw := patch[k]
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			raw = nil
		}
		if k == "id" {
			var id string
			if json.Unmarshal(raw, &id) != nil || id != p.id {
				return fmt.Errorf("id %s doesn't match the project %q", raw, p.id)
			}
			continue
		}
		if slices.Contains(readOnly, k) {
			continue
		}
		var err error
		switch k {
		case "name", "status", "summary", "stands":
			var s string
			err = decode(raw, &s)
			s = strings.TrimSpace(s)
			switch {
			case err != nil:
			case k == "name" && s == "":
				err = errors.New("can't be empty")
			case k == "name":
				name = s
			case k == "status" && !knownStatus(s):
				err = fmt.Errorf("unknown status %q: use one of %s", s, strings.Join(statusIDs(), ", "))
			case k == "stands":
				f.body = ""
				if s != "" {
					f.body = s + "\n"
				}
			default:
				f.setStr(k, s)
			}
		case "tags", "related":
			var list []string
			err = decode(raw, &list)
			f.setList(k, cleanList(list))
		case "links":
			var links map[string]string
			err = decode(raw, &links)
			for lk, v := range links {
				if strings.TrimSpace(v) == "" {
					delete(links, lk)
				}
			}
			f.setDict(k, links)
		case "hidden", "pinned":
			var v bool
			err = decode(raw, &v)
			f.setFlag(k, v)
		default:
			return fmt.Errorf("unknown field %q (can set: %s)", k, strings.Join(patchable, ", "))
		}
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	if name != "" && name != readSettings(p.backlog()).name {
		if _, err := a.backlog(p.home, "config", "set", "projectName", name); err != nil {
			return err
		}
	}
	f.set("updated_date", frontKey{rest: "'" + now.UTC().Format("2006-01-02T15:04:05Z") + "'"})
	return writeAtomic(p.backlog(projectDoc), f.bytes())
}

func decode(raw json.RawMessage, v any) error {
	if raw == nil {
		return nil
	}
	err := json.Unmarshal(raw, v)
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return fmt.Errorf("expected %s, got %s", typeErr.Type, typeErr.Value)
	}
	return err
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// cleanList trims items and drops empty ones and repeats.
func cleanList(list []string) []string {
	var out []string
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

type initOptions struct {
	name, prefix string
	status       string   // paused when empty
	local        bool     // keep backlog/ out of the project's git repo
	folders      []string // for a category's backlog: the folders it covers
}

// initProject gives a folder a backlog, unless it has one, and a Project.md.
func (a *app) initProject(c *config, p place, o initOptions) error {
	if p.tracked {
		return fmt.Errorf("%s already has %s", p.id, p.backlog(projectDoc))
	}
	if o.folders != nil {
		p.home = filepath.Dir(p.dir)
	}
	git := exists(filepath.Join(p.home, ".git"))
	if o.local {
		if !git {
			return fmt.Errorf("--local: %s isn't a git repo of its own", p.home)
		}
		if err := excludeFromGit(p.home, "/"+backlogDir+"/"); err != nil {
			return err
		}
	}
	if !exists(p.backlog("config.yml")) {
		prefix, err := c.freePrefix(p, o.prefix)
		if err != nil {
			return err
		}
		args := []string{"init", firstOf(o.name, filepath.Base(p.dir)), "--defaults", "--no-agent-instructions", "--task-prefix", strings.ToLower(prefix)}
		if !git || o.local {
			args = append(args, "--no-git")
		} else {
			args = append(args, "--check-branches", "false", "--include-remote", "false")
		}
		if _, err := a.backlog(p.home, args...); err != nil {
			return err
		}
	}
	if _, err := a.backlog(p.home, "doc", "create", "Project"); err != nil {
		return err
	}
	f, err := readProjectDoc(p.backlog())
	if err != nil {
		return err
	}
	f.setStr("status", firstOf(o.status, "paused"))
	f.setList("folders", o.folders)
	return writeAtomic(p.backlog(projectDoc), f.bytes())
}

// create makes the folder of a new project, <category>/<name>, and starts its
// backlog, as an idea; fill then says what it is. If any of that fails, the
// folder is removed again.
func (a *app) create(c *config, id string, o initOptions, fill func(place) error) error {
	category, name, _ := strings.Cut(id, "/")
	_, categories, _, err := c.places()
	if err != nil {
		return err
	}
	if !slices.Contains(categories, category) {
		return fmt.Errorf("no category %q in %s: use one of %s, or make its folder first", category, c.root, strings.Join(categories, ", "))
	}
	if name == "" || skipName(name) || strings.HasPrefix(name, "-") || strings.ContainsFunc(name, func(r rune) bool { return r == '/' || unicode.IsControl(r) }) {
		return fmt.Errorf("%q can't be a project folder's name", name)
	}
	p := place{id: id, dir: filepath.Join(c.root, category, name)}
	p.home = p.dir
	if err := os.Mkdir(p.dir, 0o755); errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists", id)
	} else if err != nil {
		return err
	}
	o.status = "idea"
	err = a.initProject(c, p, o)
	if err == nil {
		p.tracked = true
		err = fill(p)
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(p.dir)) // made above, so nothing else is in it
	}
	return nil
}

// excludeFromGit adds a pattern to the repo's info/exclude, which git reads like
// a .gitignore that is never committed.
func excludeFromGit(repo, pattern string) error {
	path, err := gitOut(repo, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(repo, path)
	}
	b, _ := os.ReadFile(path)
	if slices.Contains(strings.Split(string(b), "\n"), pattern) {
		return nil
	}
	if len(b) > 0 && !bytes.HasSuffix(b, []byte("\n")) {
		b = append(b, '\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, pattern+"\n"...), 0o644)
}

var notLetter = regexp.MustCompile(`[^A-Za-z]+`)

// freePrefix checks the prefix asked for, or makes one of the folder's name:
// its first word, its initials, the whole name, then that with the category's
// before it. Prefixes are unique across projects, so a task id says which project
// it is in.
func (c *config) freePrefix(p place, want string) (string, error) {
	taken := map[string]string{"TASK": "Backlog.md", "DRAFT": "Backlog.md", "DOC": "Backlog.md", "DECISION": "Backlog.md"}
	list, _, _, err := c.places()
	if err != nil {
		return "", err
	}
	for _, other := range list {
		if s := readSettings(other.backlog()); s.prefix != "" {
			taken[s.prefix] = other.id
		}
	}
	if want != "" {
		want = strings.ToUpper(want)
		if notLetter.MatchString(want) {
			return "", fmt.Errorf("prefix %q: letters only", want)
		}
		if by, ok := taken[want]; ok {
			return "", fmt.Errorf("prefix %s is taken by %s", want, by)
		}
		return want, nil
	}
	words := strings.Fields(notLetter.ReplaceAllString(filepath.Base(p.dir), " "))
	initials := ""
	for _, w := range words {
		initials += w[:1]
	}
	whole := strings.Join(words, "")
	category := notLetter.ReplaceAllString(filepath.Base(filepath.Dir(p.dir)), "")
	for _, try := range []string{firstOf(words...), initials, whole, category + whole} {
		if try = strings.ToUpper(try); len(try) >= 2 && taken[try] == "" {
			return try, nil
		}
	}
	return "", fmt.Errorf("no free task prefix for %s: give one with --prefix", p.id)
}

// validateProjects checks every backlog on the board.
func (c *config) validateProjects() (errs, warns, untracked []string, tracked int, err error) {
	list, _, covered, err := c.places()
	if err != nil {
		return nil, nil, nil, 0, err
	}
	ids := map[string]bool{}
	for _, p := range list {
		ids[p.id] = true
	}
	for id := range covered {
		ids[id] = true
	}
	prefixes := map[string]string{}
	for _, p := range list {
		if !p.tracked {
			untracked = append(untracked, p.id)
			continue
		}
		tracked++
		pr, err := p.read()
		if err != nil {
			errs = append(errs, p.id+": "+err.Error())
			continue
		}
		if !knownStatus(pr.Status) {
			errs = append(errs, fmt.Sprintf("%s: unknown status %q (use one of %s)", p.id, pr.Status, strings.Join(statusIDs(), ", ")))
		}
		if n := utf8.RuneCountInString(pr.Summary); n > maxSummary {
			warns = append(warns, fmt.Sprintf("%s: summary is %d characters (limit %d)", p.id, n, maxSummary))
		}
		for _, rel := range pr.Related {
			if !ids[rel] {
				warns = append(warns, fmt.Sprintf("%s: related %q matches no project", p.id, rel))
			}
		}
		prefix := readSettings(p.backlog()).prefix
		if prefix == "" {
			errs = append(errs, p.id+": no task_prefix in backlog/config.yml")
		} else if other := prefixes[prefix]; other != "" {
			errs = append(errs, fmt.Sprintf("%s: task prefix %s is also %s's", p.id, prefix, other))
		}
		prefixes[prefix] = p.id
		_, bad := p.tasks()
		for _, name := range bad {
			errs = append(errs, p.id+": can't read "+name)
		}
	}
	return errs, warns, untracked, tracked, nil
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once the rename has happened
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
