package main

// Tasks are read straight from the files in backlog/tasks and changed only
// through the `backlog` CLI, which keeps their history, order and ids right.
//
// Four labels mean something to the board:
//
//	note      a note Jonas left on the card for Claude; done when it is answered
//	waiting   waits for something outside: a person, a parcel
//	deferred  not now, so never offered as the next task
//	owner     Jonas's to do, not an agent's

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	labelNote     = "note"
	labelWaiting  = "waiting"
	labelDeferred = "deferred"

	stageTodo  = "todo"
	stageDoing = "doing"
	stageDone  = "done"

	authorOwner = "@owner"
	authorAgent = "@claude"

	maxExcerpt  = 600
	maxNote     = 4000
	maxTitle    = 90 // a note's title, cut from its text
	soonDays    = 3  // a task due within this many days asks for attention
	fromOwner   = "owner"
	fromAgent   = "agent"
	sectionTmpl = "<!-- SECTION:%s:BEGIN -->"
)

type task struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Status    string     `json:"status"` // as the backlog names it
	Stage     string     `json:"stage"`  // todo, doing or done
	Priority  string     `json:"priority,omitempty"`
	Labels    []string   `json:"labels"`
	Due       string     `json:"due,omitempty"`
	BlockedBy []string   `json:"blocked_by"` // open tasks it depends on
	Questions []question `json:"questions"`  // unanswered
	Answered  []question `json:"answered"`   // answered on the board, and not yet taken up by Claude; a note has them in its thread
	Text      string     `json:"text"`       // the description, cut short unless it's a note
	Thread    []message  `json:"thread"`     // a note's comments, questions, answers and result
	Created   string     `json:"created"`
	File      string     `json:"file"`

	updated time.Time
	ordinal float64
	deps    []string
}

type question struct {
	N          int    `json:"n"`
	Text       string `json:"text"`
	At         string `json:"at"`
	Answer     string `json:"answer,omitempty"`
	AnsweredAt string `json:"answered_at,omitempty"`

	by, answeredBy string
}

type message struct {
	From string `json:"from"` // owner or agent
	Text string `json:"text"`
	At   string `json:"at"`
}

func (t *task) has(label string) bool { return slices.Contains(t.Labels, label) }

// asked is a note Claude answered with a question.
func (t *task) asked() bool { return len(t.Questions) > 0 }

// tasks reads the project's tasks in board order; bad names files that aren't
// readable as one.
func (p place) tasks() (list []*task, bad []string) {
	dir := p.backlog("tasks")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	st := readSettings(p.backlog()).statuses
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue // moved while we looked
		}
		t := parseTask(b, st)
		if t == nil {
			bad = append(bad, filepath.Join(dir, e.Name()))
			continue
		}
		t.File = filepath.Join(dir, e.Name())
		list = append(list, t)
	}
	open := map[string]bool{}
	for _, t := range list {
		if t.Stage != stageDone {
			open[t.ID] = true
		}
	}
	for _, t := range list {
		for _, d := range t.deps {
			if d = strings.ToUpper(d); open[d] {
				t.BlockedBy = append(t.BlockedBy, d)
			}
		}
	}
	slices.SortStableFunc(list, compareTasks)
	return list, bad
}

var (
	priorities = map[string]int{"high": 0, "medium": 1, "": 2, "low": 3}
	stages     = map[string]int{stageDoing: 0, stageTodo: 1, stageDone: 2}
)

// compareTasks orders what is in progress first, then by priority, due date and
// the backlog's own order.
func compareTasks(a, b *task) int {
	due := func(t *task) string { return firstOf(t.Due, "9999") }
	return cmp.Or(
		cmp.Compare(stages[a.Stage], stages[b.Stage]),
		cmp.Compare(priorities[a.Priority], priorities[b.Priority]),
		cmp.Compare(due(a), due(b)),
		cmp.Compare(a.ordinal, b.ordinal),
		cmp.Compare(a.ID, b.ID),
	)
}

func parseTask(b []byte, st []string) *task {
	f, ok := parseFront(b)
	if !ok || f.str("id") == "" {
		return nil
	}
	t := &task{
		ID:        strings.ToUpper(f.str("id")),
		Title:     f.str("title"),
		Status:    f.str("status"),
		Stage:     stageDoing,
		Priority:  strings.ToLower(f.str("priority")),
		Labels:    nonNil(f.list("labels")),
		Due:       f.str("due_date"),
		BlockedBy: []string{},
		Questions: []question{},
		Answered:  []question{},
		Thread:    []message{},
		Created:   f.str("created_date"),
		deps:      f.list("dependencies"),
	}
	switch {
	case strings.EqualFold(t.Status, st[0]):
		t.Stage = stageTodo
	case strings.EqualFold(t.Status, st[len(st)-1]):
		t.Stage = stageDone
	}
	t.ordinal, _ = strconv.ParseFloat(f.str("ordinal"), 64)
	t.updated = parseTime(firstOf(f.str("updated_date"), t.Created))
	t.Text = section(f.body, "DESCRIPTION")
	qs := parseQuestions(section(f.body, "QUESTIONS"))
	for _, q := range qs {
		if q.Answer == "" {
			t.Questions = append(t.Questions, q)
		}
	}
	comments := parseComments(f.body)
	if !t.has(labelNote) {
		if t.Stage != stageDone {
			t.Answered = append(t.Answered, notTakenUp(qs, comments)...)
		}
		if utf8.RuneCountInString(t.Text) > maxExcerpt {
			t.Text = strings.TrimSpace(string([]rune(t.Text)[:maxExcerpt])) + "…"
		}
		return t
	}
	t.Thread = append(t.Thread, comments...)
	for _, q := range qs {
		t.Thread = append(t.Thread, message{sender(q.by, fromAgent), q.Text, q.At})
		if q.Answer != "" {
			t.Thread = append(t.Thread, message{sender(q.answeredBy, fromOwner), q.Answer, q.AnsweredAt})
		}
	}
	if s := section(f.body, "FINAL_SUMMARY"); s != "" {
		t.Thread = append(t.Thread, message{fromAgent, s, firstOf(doneAt(&f, st), f.str("updated_date"))})
	}
	slices.SortStableFunc(t.Thread, func(a, b message) int { return parseTime(a.At).Compare(parseTime(b.At)) })
	return t
}

// notTakenUp is the answers given on the board since Claude last commented on
// the task or asked something. One that a session wrote down from the chat has
// another author: that session knows it already.
func notTakenUp(qs []question, comments []message) []question {
	var last time.Time
	heard := func(from, at string) {
		if t := parseTime(at); from == fromAgent && t.After(last) {
			last = t
		}
	}
	for _, m := range comments {
		heard(m.From, m.At)
	}
	for _, q := range qs {
		heard(sender(q.by, fromAgent), q.At)
	}
	return slices.DeleteFunc(slices.Clone(qs), func(q question) bool {
		return q.answeredBy != authorOwner || !parseTime(q.AnsweredAt).After(last)
	})
}

func sender(author, otherwise string) string {
	switch author {
	case "":
		return otherwise
	case authorAgent:
		return fromAgent
	}
	return fromOwner
}

// parseTime reads Backlog.md's timestamps, and the plain dates older ones had.
func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// doneAt is when the task last moved to its final status.
func doneAt(f *front, st []string) string {
	k := f.key("workflow_history")
	if k == nil {
		return ""
	}
	at, done := "", ""
	for _, l := range k.block {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
		if v, ok := strings.CutPrefix(l, "at:"); ok {
			at = unquote(strings.TrimSpace(v))
		}
		if v, ok := strings.CutPrefix(l, "status:"); ok && strings.EqualFold(unquote(strings.TrimSpace(v)), st[len(st)-1]) {
			done = at
		}
	}
	return done
}

// section is the text between a body's SECTION markers.
func section(body, name string) string {
	begin := fmt.Sprintf(sectionTmpl, name)
	_, rest, ok := strings.Cut(body, begin)
	if !ok {
		return ""
	}
	text, _, _ := strings.Cut(rest, strings.Replace(begin, "BEGIN", "END", 1))
	return strings.TrimSpace(text)
}

var (
	questionHead = regexp.MustCompile(`^### Q(\d+)\s*$`)
	questionMeta = regexp.MustCompile(`^(Asked|Answered) (\S+)(?: by (.+))?$`)
)

// parseQuestions reads the "### Q1 / Asked … / > text / Answered … / > text"
// blocks of a task.
func parseQuestions(s string) []question {
	var out []question
	answering := false
	for _, line := range strings.Split(s, "\n") {
		if m := questionHead.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			out = append(out, question{N: n})
			answering = false
			continue
		}
		if len(out) == 0 {
			continue
		}
		q := &out[len(out)-1]
		if m := questionMeta.FindStringSubmatch(line); m != nil {
			if answering = m[1] == "Answered"; answering {
				q.AnsweredAt, q.answeredBy = m[2], m[3]
			} else {
				q.At, q.by = m[2], m[3]
			}
			continue
		}
		if text, ok := strings.CutPrefix(line, ">"); ok {
			text = strings.TrimPrefix(text, " ")
			if answering {
				q.Answer = strings.TrimPrefix(q.Answer+"\n"+text, "\n")
			} else {
				q.Text = strings.TrimPrefix(q.Text+"\n"+text, "\n")
			}
		}
	}
	return out
}

// parseComments reads the comments section: "author: … / created: …" headers and
// texts in turn, with a --- line after each.
func parseComments(body string) []message {
	_, rest, ok := strings.Cut(body, "<!-- COMMENTS:BEGIN -->")
	if !ok {
		return nil
	}
	rest, _, _ = strings.Cut(rest, "<!-- COMMENTS:END -->")
	var parts []string
	cur := []string{}
	for _, line := range strings.Split(rest, "\n") {
		if line == "---" {
			parts = append(parts, strings.TrimSpace(strings.Join(cur, "\n")))
			cur = nil
			continue
		}
		cur = append(cur, line)
	}
	var out []message
	for i := 0; i+1 < len(parts); i += 2 {
		m := message{Text: parts[i+1]}
		author := ""
		for _, line := range strings.Split(parts[i], "\n") {
			if v, ok := strings.CutPrefix(line, "author: "); ok {
				author = strings.TrimSpace(v)
			}
			if v, ok := strings.CutPrefix(line, "created: "); ok {
				m.At = strings.TrimSpace(v)
			}
		}
		m.From = sender(author, fromOwner)
		out = append(out, m)
	}
	return out
}

// nextTask is the first task someone could work on now; list is in board order.
func nextTask(list []*task) *task {
	for _, t := range list {
		if t.Stage != stageDone && len(t.BlockedBy) == 0 && !t.has(labelNote) && !t.has(labelWaiting) && !t.has(labelDeferred) {
			return t
		}
	}
	return nil
}

// dueSoon reports an open task due within soonDays, or overdue.
func dueSoon(t *task, now time.Time) bool {
	return t.Stage != stageDone && t.Due != "" && t.Due <= now.AddDate(0, 0, soonDays).Format("2006-01-02")
}

// runBacklog runs the backlog CLI in dir. Its message is the error's text.
func runBacklog(dir string, args ...string) (string, error) {
	bin, err := exec.LookPath("backlog")
	if err != nil {
		return "", errors.New("the backlog command isn't on PATH (npm:backlog.md in ~/.config/mise/config.toml; `mise install` gets it)")
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return text, fmt.Errorf("backlog %s: %s", args[0], firstOf(text, err.Error()))
	}
	return text, nil
}

// taskChange is one change to a project's tasks from the board or the CLI.
type taskChange struct {
	Op     string `json:"op"`
	Task   string `json:"task"`
	Number int    `json:"number"` // the question answered
	Text   string `json:"text"`
}

// changeTask makes the change as the owner:
//
//	add, note             a new task, or a note for Claude (text)
//	start, stop, done     to In Progress, To Do, Done
//	answer                a question (number, text)
//	reply                 to a note: answers its open question, else a comment
//	                      that puts it back in the queue
//	reopen                an answered note goes back in the queue
//	clear                 an answered note has been read: it stays as a done task
//	archive               off the board; the file moves to backlog/archive
func (a *app) changeTask(p place, ch taskChange) (string, error) {
	text := strings.TrimSpace(ch.Text)
	if n := utf8.RuneCountInString(text); n > maxNote {
		return "", fmt.Errorf("the text is %d characters (limit %d)", n, maxNote)
	}
	if text == "" && slices.Contains([]string{"add", "note", "answer", "reply"}, ch.Op) {
		return "", fmt.Errorf("%s needs text", ch.Op)
	}
	st := readSettings(p.backlog()).statuses
	run := func(args ...string) (string, error) { return a.backlog(p.home, args...) }
	switch ch.Op {
	case "add":
		title := strings.Join(strings.Fields(text), " ")
		return run("task", "create", "--", title)
	case "note":
		return run("task", "create", "-l", labelNote, "-d", text, "--", noteTitle(text))
	}

	list, _ := p.tasks()
	i := slices.IndexFunc(list, func(t *task) bool { return strings.EqualFold(t.ID, strings.TrimSpace(ch.Task)) })
	if i < 0 {
		return "", fmt.Errorf("no task %q in %s", ch.Task, p.id)
	}
	t := list[i]
	edit := func(args ...string) (string, error) { return run(append([]string{"task", "edit", t.ID}, args...)...) }
	switch ch.Op {
	case "start":
		if len(st) < 3 {
			return "", fmt.Errorf("%s has no status between %s and %s", p.id, st[0], st[len(st)-1])
		}
		return edit("-s", st[1])
	case "stop", "reopen":
		return edit("-s", st[0])
	case "done":
		return edit("-s", st[len(st)-1])
	case "answer":
		return run("task", "answer", "--author", authorOwner, "--", t.ID, strconv.Itoa(ch.Number), text)
	case "reply":
		if t.asked() {
			return run("task", "answer", "--author", authorOwner, "--", t.ID, strconv.Itoa(t.Questions[0].N), text)
		}
		return edit("-s", st[0], "--comment", text, "--comment-author", authorOwner)
	case "clear":
		return edit("--remove-label", labelNote)
	case "archive":
		return run("task", "archive", t.ID)
	}
	return "", fmt.Errorf("unknown op %q", ch.Op)
}

// noteTitle is the start of a note, for its task's title and file name.
func noteTitle(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	line = strings.Join(strings.Fields(line), " ")
	if utf8.RuneCountInString(line) <= maxTitle {
		return line
	}
	cut := string([]rune(line)[:maxTitle])
	if i := strings.LastIndex(cut, " "); i > maxTitle/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:.") + "…"
}
