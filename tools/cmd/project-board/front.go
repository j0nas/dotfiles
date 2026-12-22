package main

// The frontmatter of the Markdown files Backlog.md writes: enough YAML to read
// what it (js-yaml) emits, and to change single keys without touching the rest.
// Values are strings, lists of strings or flat maps; anything deeper (a task's
// workflow_history) keeps its raw lines.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type frontKey struct {
	name  string
	rest  string   // after the colon, on the key's own line
	block []string // the indented or "- " lines below it
}

type front struct {
	keys []frontKey
	body string // everything after the closing ---
}

var topKey = regexp.MustCompile(`^([A-Za-z_][\w-]*):(?:\s+(.*))?$`)

// parseFront splits a file into its frontmatter and body; ok is false when it
// has no frontmatter.
func parseFront(b []byte) (f front, ok bool) {
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	rest, found := strings.CutPrefix(s, "---\n")
	if !found {
		return front{body: s}, false
	}
	head, body, found := strings.Cut(rest, "\n---\n")
	if !found {
		if head, found = strings.CutSuffix(rest, "\n---"); !found {
			return front{body: s}, false
		}
	}
	for _, line := range strings.Split(head, "\n") {
		if m := topKey.FindStringSubmatch(line); m != nil {
			f.keys = append(f.keys, frontKey{name: m[1], rest: strings.TrimSpace(m[2])})
		} else if n := len(f.keys); n > 0 {
			f.keys[n-1].block = append(f.keys[n-1].block, line)
		}
	}
	f.body = body
	return f, true
}

func (f *front) key(name string) *frontKey {
	i := slices.IndexFunc(f.keys, func(k frontKey) bool { return k.name == name })
	if i < 0 {
		return nil
	}
	return &f.keys[i]
}

// str reads a scalar; "" when the key is missing.
func (f *front) str(name string) string {
	k := f.key(name)
	if k == nil {
		return ""
	}
	return scalar(k.rest, k.block)
}

func (f *front) flag(name string) bool { return f.str(name) == "true" }

// list reads a [a, b] or "- a" list.
func (f *front) list(name string) []string {
	k := f.key(name)
	if k == nil {
		return nil
	}
	if inner, ok := strings.CutPrefix(k.rest, "["); ok {
		inner = strings.TrimSuffix(strings.TrimSpace(inner+strings.Join(k.block, " ")), "]")
		var out []string
		for _, v := range splitFlow(inner) {
			if v = unquote(strings.TrimSpace(v)); v != "" {
				out = append(out, v)
			}
		}
		return out
	}
	var out []string
	var rest string
	var block []string
	open := false
	flush := func() {
		if open {
			out = append(out, scalar(rest, block))
		}
	}
	for _, line := range k.block {
		if item, ok := strings.CutPrefix(strings.TrimLeft(line, " "), "- "); ok {
			flush()
			rest, block, open = strings.TrimSpace(item), nil, true
		} else {
			block = append(block, line)
		}
	}
	flush()
	return out
}

// dict reads a flat map of scalars.
func (f *front) dict(name string) map[string]string {
	out := map[string]string{}
	k := f.key(name)
	if k == nil {
		return out
	}
	var key, rest string
	var block []string
	indent := -1
	flush := func() {
		if key != "" {
			out[key] = scalar(rest, block)
		}
	}
	for _, line := range k.block {
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" {
			continue
		}
		depth := len(line) - len(trimmed)
		if indent < 0 {
			indent = depth
		}
		name, val, ok := strings.Cut(trimmed, ":")
		if depth == indent && ok {
			flush()
			key, rest, block = unquote(name), strings.TrimSpace(val), nil
		} else {
			block = append(block, line)
		}
	}
	flush()
	return out
}

// scalar reads one value: what follows the key, and the lines below it when it
// is folded (>-), literal (|-) or simply continued.
func scalar(rest string, block []string) string {
	if strings.HasPrefix(rest, ">") || strings.HasPrefix(rest, "|") {
		var lines []string
		for _, l := range block {
			lines = append(lines, strings.TrimSpace(l))
		}
		if rest[0] == '|' {
			return strings.TrimSpace(strings.Join(lines, "\n"))
		}
		var b strings.Builder
		for _, l := range lines {
			switch {
			case l == "":
				b.WriteByte('\n')
			case b.Len() > 0 && !strings.HasSuffix(b.String(), "\n"):
				b.WriteString(" " + l)
			default:
				b.WriteString(l)
			}
		}
		return strings.TrimSpace(b.String())
	}
	for _, l := range block {
		rest += " " + strings.TrimSpace(l)
	}
	return unquote(strings.TrimSpace(rest))
}

func unquote(v string) string {
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	}
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if s, err := strconv.Unquote(v); err == nil {
			return s
		}
		return v[1 : len(v)-1]
	}
	if v == "null" || v == "~" {
		return ""
	}
	return v
}

// splitFlow splits the inside of a [a, 'b, c'] list on its commas.
func splitFlow(s string) []string {
	var out []string
	var quote rune
	start := 0
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ',':
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// set replaces a key's value, or appends the key. An empty value removes it.
func (f *front) set(name string, k frontKey) {
	k.name = name
	empty := k.rest == "" && len(k.block) == 0
	i := slices.IndexFunc(f.keys, func(k frontKey) bool { return k.name == name })
	switch {
	case i >= 0 && empty:
		f.keys = slices.Delete(f.keys, i, i+1)
	case i >= 0:
		f.keys[i] = k
	case !empty:
		f.keys = append(f.keys, k)
	}
}

func (f *front) setStr(name, v string) {
	if v == "" {
		f.set(name, frontKey{})
		return
	}
	f.set(name, frontKey{rest: quote(v)})
}

func (f *front) setFlag(name string, v bool) {
	if v {
		f.set(name, frontKey{rest: "true"})
	} else {
		f.set(name, frontKey{})
	}
}

func (f *front) setList(name string, list []string) {
	var k frontKey
	for _, v := range list {
		k.block = append(k.block, "  - "+quote(v))
	}
	f.set(name, k)
}

func (f *front) setDict(name string, m map[string]string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var k frontKey
	for _, n := range keys {
		k.block = append(k.block, "  "+quote(n)+": "+quote(m[n]))
	}
	f.set(name, k)
}

var plainScalar = regexp.MustCompile(`^[A-Za-zÀ-ÿ][\wÀ-ÿ /.()+-]*$`)

// quote writes a scalar on one line, in single quotes unless it is plainly a
// string without them.
func quote(v string) string {
	v = strings.Join(strings.Fields(v), " ")
	if plainScalar.MatchString(v) && !slices.Contains([]string{"true", "false", "null", "yes", "no", "on", "off", "y", "n"}, strings.ToLower(v)) {
		return v
	}
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}

func (f *front) bytes() []byte {
	var b strings.Builder
	b.WriteString("---\n")
	for _, k := range f.keys {
		b.WriteString(k.name + ":")
		if k.rest != "" {
			b.WriteString(" " + k.rest)
		}
		b.WriteByte('\n')
		for _, l := range k.block {
			b.WriteString(l + "\n")
		}
	}
	b.WriteString("---\n" + f.body)
	return []byte(b.String())
}
