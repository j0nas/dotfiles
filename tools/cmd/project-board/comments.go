package main

// Comments are what the owner leaves on a card for Claude to deal with later,
// the way Touchup's reviewers leave items for a site's agent. A comment waits
// as open until a pass over the board (the project-board skill: "process the
// board") reads the queue with `project-board comments`, updates the card and
// the project's documents, and answers each one with resolve, dismiss or reply.
// The owner reads the answers in the board's drawer, and clears them there or
// replies, which puts the comment back in the queue.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type comment struct {
	ID      string  `json:"id"`
	Text    string  `json:"text"`
	Created string  `json:"created"`
	Status  string  `json:"status"` // open, resolved or dismissed
	Replies []reply `json:"replies,omitempty"`
}

type reply struct {
	From string `json:"from"` // owner (the board) or agent (the CLI)
	Text string `json:"text"`
	At   string `json:"at"`
}

const (
	fromOwner  = "owner"
	fromAgent  = "agent"
	maxComment = 4000
)

var commentStatuses = []string{"open", "resolved", "dismissed"}

// commentOps are the changes to a comment; ownerOps are the ones the board may
// make. Resolving and dismissing are the agent's answer, so they need the CLI.
var (
	commentOps = []string{"add", "reply", "resolve", "dismiss", "reopen", "delete"}
	ownerOps   = []string{"add", "reply", "reopen", "delete"}
)

func openCount(cs []*comment) int {
	n := 0
	for _, c := range cs {
		if c.Status == "open" {
			n++
		}
	}
	return n
}

// newCommentID returns six hex digits no comment in the registry has yet.
func newCommentID(reg *registry) string {
	for {
		b := make([]byte, 3)
		rand.Read(b)
		id := hex.EncodeToString(b)
		if _, _, err := reg.findComment(id); err != nil {
			return id
		}
	}
}

// findComment finds a comment by its id, or by a unique prefix of at least 3
// characters.
func (r *registry) findComment(id string) (*project, *comment, error) {
	id = strings.TrimSpace(id)
	var hp *project
	var hc *comment
	n := 0
	for _, p := range r.Projects {
		for _, c := range p.Comments {
			if c.ID == id {
				return p, c, nil
			}
			if len(id) >= 3 && strings.HasPrefix(c.ID, id) {
				hp, hc, n = p, c, n+1
			}
		}
	}
	switch {
	case n == 1:
		return hp, hc, nil
	case n > 1:
		return nil, nil, fmt.Errorf("comment %q matches %d comments; give more of its id", id, n)
	}
	return nil, nil, fmt.Errorf("no comment %q", id)
}

// applyComment makes one change to p's comments. add needs text; dismiss needs
// text, the reason; reply needs text. A reply from the owner reopens a closed
// comment, so a follow-up goes back in the queue.
func applyComment(reg *registry, p *project, op, id, text, from string, now time.Time) (*comment, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > maxComment {
		return nil, fmt.Errorf("the text is %d characters (limit %d)", utf8.RuneCountInString(text), maxComment)
	}
	at := now.Format(time.RFC3339)
	if op == "add" {
		if text == "" {
			return nil, errors.New("a comment needs text")
		}
		c := &comment{ID: newCommentID(reg), Text: text, Created: at, Status: "open"}
		p.Comments = append(p.Comments, c)
		return c, nil
	}
	if !slices.Contains(commentOps, op) {
		return nil, fmt.Errorf("unknown op %q (use one of %s)", op, strings.Join(commentOps, ", "))
	}
	i := slices.IndexFunc(p.Comments, func(c *comment) bool { return c.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("no comment %q on %s", id, p.ID)
	}
	c := p.Comments[i]
	if (op == "reply" || op == "dismiss") && text == "" {
		return nil, fmt.Errorf("%s needs text", op)
	}
	switch op {
	case "delete":
		p.Comments = slices.Delete(p.Comments, i, i+1)
		return c, nil
	case "resolve":
		c.Status = "resolved"
	case "dismiss":
		c.Status = "dismissed"
	case "reopen":
		c.Status = "open"
	case "reply":
		if from == fromOwner {
			c.Status = "open"
		}
	}
	if text != "" {
		c.Replies = append(c.Replies, reply{From: from, Text: text, At: at})
	}
	return c, nil
}

// validateComments checks the comments of every project; ids are unique
// across the registry, since the CLI finds a comment by its id alone.
func validateComments(r *registry) (errs []string) {
	seen := map[string]string{}
	for _, p := range r.Projects {
		for i, c := range p.Comments {
			label := fmt.Sprintf("%s: comments[%d]", p.ID, i)
			if c == nil {
				errs = append(errs, label+": null")
				continue
			}
			if c.ID == "" {
				errs = append(errs, label+": no id")
			} else if other, dup := seen[c.ID]; dup {
				errs = append(errs, fmt.Sprintf("%s: id %s is also on %s", label, c.ID, other))
			}
			seen[c.ID] = p.ID
			if strings.TrimSpace(c.Text) == "" {
				errs = append(errs, label+": no text")
			}
			if !slices.Contains(commentStatuses, c.Status) {
				errs = append(errs, fmt.Sprintf("%s: unknown status %q (use one of %s)", label, c.Status, strings.Join(commentStatuses, ", ")))
			}
		}
	}
	return errs
}

// comments lists the queue: open comments, or with --all every comment.
func (a *app) comments(args []string) error {
	fs := a.flags("comments")
	all := fs.Bool("all", false, "resolved and dismissed comments too")
	asJSON := fs.Bool("json", false, "JSON")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	c := a.config()
	reg, err := loadRegistry(c.registry)
	if err != nil {
		return err
	}
	type entry struct {
		Project  string     `json:"project"`
		Name     string     `json:"name"`
		Status   string     `json:"status"`
		Path     string     `json:"path"`
		Comments []*comment `json:"comments"`
	}
	var out []entry
	total := 0
	for _, p := range reg.Projects {
		var cs []*comment
		for _, cm := range p.Comments {
			if *all || cm.Status == "open" {
				cs = append(cs, cm)
			}
		}
		if len(cs) == 0 {
			continue
		}
		total += len(cs)
		out = append(out, entry{p.ID, p.Name, p.Status, c.projectPath(p.ID), cs})
	}
	if *asJSON {
		if out == nil {
			out = []entry{}
		}
		enc := json.NewEncoder(a.stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	if total == 0 {
		if *all {
			fmt.Fprintln(a.stdout, "No comments.")
		} else {
			fmt.Fprintln(a.stdout, "No open comments.")
		}
		return nil
	}
	for i, e := range out {
		if i > 0 {
			fmt.Fprintln(a.stdout)
		}
		fmt.Fprintf(a.stdout, "%s (%s)  %s\n", e.Name, e.Project, e.Status)
		for _, cm := range e.Comments {
			printComment(a.stdout, cm, "  ")
		}
	}
	kind := "open comment"
	if *all {
		kind = "comment"
	}
	fmt.Fprintf(a.stdout, "\n%s on %s\n", pluralize(total, kind), pluralize(len(out), "project"))
	return nil
}

func printComment(w io.Writer, cm *comment, indent string) {
	fmt.Fprintf(w, "%s%s  %s  %s\n", indent, cm.ID, shortTime(cm.Created), cm.Status)
	for _, line := range strings.Split(cm.Text, "\n") {
		fmt.Fprintf(w, "%s  > %s\n", indent, line)
	}
	for _, r := range cm.Replies {
		who := "You"
		if r.From == fromAgent {
			who = "Claude"
		}
		fmt.Fprintf(w, "%s  %s, %s: %s\n", indent, who, shortTime(r.At), strings.ReplaceAll(r.Text, "\n", "\n"+indent+"    "))
	}
}

func pluralize(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// comment adds one: `comment [ID|PATH] TEXT`.
func (a *app) comment(args []string) error {
	fs := a.flags("comment")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	var target, text string
	switch len(pos) {
	case 1:
		text = pos[0]
	case 2:
		target, text = pos[0], pos[1]
	default:
		return errors.New("comment: give [ID|PATH] and the text, quoted")
	}
	c := a.config()
	reg, err := loadRegistry(c.registry)
	if err != nil {
		return err
	}
	id, err := a.resolve(c, reg, target)
	if err != nil {
		return err
	}
	p := reg.find(id)
	if p == nil {
		// As on the board, a folder without an entry gets one.
		if st, err := os.Stat(c.projectPath(id)); err != nil || !st.IsDir() {
			return fmt.Errorf("no folder %s", c.projectPath(id))
		}
		p = &project{ID: id, Name: filepath.Base(c.projectPath(id)), Status: "paused"}
		reg.Projects = append(reg.Projects, p)
	}
	cm, err := applyComment(reg, p, "add", "", text, fromOwner, a.now())
	if err != nil {
		return err
	}
	if err := reg.save(c.registry); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "queued %s on %s\n", cm.ID, id)
	return nil
}

// answer is reply, resolve, dismiss and reopen: `<op> COMMENT [TEXT]`, as the
// agent.
func (a *app) answer(op string, args []string) error {
	fs := a.flags(op)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || len(pos) > 2 {
		return fmt.Errorf("%s: give the comment's id and the text, quoted", op)
	}
	text := ""
	if len(pos) == 2 {
		text = pos[1]
	}
	c := a.config()
	reg, err := loadRegistry(c.registry)
	if err != nil {
		return err
	}
	p, cm, err := reg.findComment(pos[0])
	if err != nil {
		return err
	}
	if _, err := applyComment(reg, p, op, cm.ID, text, fromAgent, a.now()); err != nil {
		return err
	}
	if err := reg.save(c.registry); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "%s %s on %s: %s\n", op, cm.ID, p.ID, cm.Status)
	return nil
}
