package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxBody = 1 << 20

func (a *app) serve(args []string) error {
	fs := a.flags("serve")
	port := fs.Int("port", 7777, "port on 127.0.0.1")
	noOpen := fs.Bool("no-open", false, "don't open the browser")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	c := a.config()
	if _, err := os.Stat(c.root); err != nil {
		return fmt.Errorf("no projects folder at %s", c.root)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return fmt.Errorf("listening on port %d: %w (another project-board running? try --port)", *port, err)
	}
	actual := ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d/", actual)
	fmt.Fprintf(a.stdout, "project-board: serving %s (Ctrl-C stops it)\n", url)
	if !*noOpen {
		if err := a.openURL(url); err != nil {
			fmt.Fprintln(a.stderr, "project-board: opening the browser:", err)
		}
	}
	srv := &http.Server{Handler: newServer(a, actual), ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

// server serves the live board. Every request rescans, so edits made elsewhere
// (backlog, set, a text editor) show up on refresh.
type server struct {
	a     *app
	hosts []string // the Host headers we answer, against DNS rebinding
	mu    sync.Mutex
	mux   *http.ServeMux
}

func newServer(a *app, port int) *server {
	p := strconv.Itoa(port)
	s := &server{a: a, hosts: []string{"127.0.0.1:" + p, "localhost:" + p}, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /{$}", s.page)
	s.mux.HandleFunc("GET /api/board", s.board)
	s.mux.HandleFunc("POST /api/project", s.project)
	s.mux.HandleFunc("POST /api/projects", s.newProject)
	s.mux.HandleFunc("POST /api/tasks", s.tasks)
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !slices.Contains(s.hosts, r.Host) {
		writeError(w, http.StatusForbidden, "unexpected Host "+strconv.Quote(r.Host))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// A browser sends Origin on every cross-origin POST; only the board's
		// own page may write.
		if o := r.Header.Get("Origin"); o != "" && !slices.Contains(s.hosts, trimScheme(o)) {
			writeError(w, http.StatusForbidden, "cross-origin request refused")
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

// trimScheme turns an http:// origin into host:port; any other scheme yields ""
// so it never matches.
func trimScheme(origin string) string {
	if rest, ok := strings.CutPrefix(origin, "http://"); ok {
		return rest
	}
	return ""
}

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(boardHTML)
}

func (s *server) board(w http.ResponseWriter, r *http.Request) {
	b, err := s.a.config().buildBoard()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// project changes fields of one project's Project.md, giving the folder a
// backlog first when it has none, and answers with the project as /api/board
// shows it.
func (s *server) project(w http.ResponseWriter, r *http.Request) {
	if patch, ok := readPatch(w, r); ok {
		s.change(w, r, func(c *config, p place) error { return s.a.patch(p, patch, c.now) })
	}
}

// newProject makes the project ?id= names, folder and all, with the fields in the
// body, and answers with its card.
func (s *server) newProject(w http.ResponseWriter, r *http.Request) {
	patch, ok := readPatch(w, r)
	if !ok {
		return
	}
	id := r.URL.Query().Get("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.a.config()
	if err := s.a.create(c, id, initOptions{}, func(p place) error { return s.a.patch(p, patch, c.now) }); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeCard(w, c, id)
}

func readPatch(w http.ResponseWriter, r *http.Request) (patch map[string]json.RawMessage, ok bool) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(&patch); err != nil || patch == nil {
		writeError(w, http.StatusBadRequest, "the body must be a JSON object of fields to set")
		return nil, false
	}
	return patch, true
}

// tasks makes one change to a project's tasks: a taskChange as JSON.
func (s *server) tasks(w http.ResponseWriter, r *http.Request) {
	var ch taskChange
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(&ch); err != nil {
		writeError(w, http.StatusBadRequest, `the body must be {"op": …, "task": …, "text": …}`)
		return
	}
	s.change(w, r, func(_ *config, p place) error {
		_, err := s.a.changeTask(p, ch)
		return err
	})
}

// change runs one edit of the project ?id= names, one at a time, and answers
// with its card. The id is only ever matched against the folder listing, never
// joined onto a path.
func (s *server) change(w http.ResponseWriter, r *http.Request, edit func(*config, place) error) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing ?id=")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.a.config()
	find := func() (place, bool) {
		list, _, _, err := c.places()
		if err != nil {
			return place{}, false
		}
		i := slices.IndexFunc(list, func(p place) bool { return p.id == id })
		if i < 0 {
			return place{}, false
		}
		return list[i], true
	}
	p, ok := find()
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("no project %q", id))
		return
	}
	if !p.tracked {
		if err := s.a.initProject(c, p, initOptions{local: hasRemote(p.dir)}); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		p, _ = find()
	}
	if err := edit(c, p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeCard(w, c, id)
}

// hasRemote says whether a folder is a repo that is pushed somewhere. The board
// can't ask whether that is public, so it keeps such a backlog out of git.
func hasRemote(dir string) bool {
	if !exists(filepath.Join(dir, ".git")) {
		return false
	}
	remote, err := gitOut(dir, "config", "--get", "remote.origin.url")
	return err == nil && remote != ""
}

func (s *server) writeCard(w http.ResponseWriter, c *config, id string) {
	b, err := c.buildBoard(id)
	if err != nil || len(b.Projects) == 0 {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("saved, but rescanning %s failed: %v", id, err))
		return
	}
	writeJSON(w, http.StatusOK, b.Projects[0])
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(append(b, '\n'))
}

func writeError(w http.ResponseWriter, code int, msg string) {
	b, _ := json.Marshal(map[string]string{"error": msg})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(append(b, '\n'))
}
