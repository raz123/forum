package dashboard

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"forum/internal/debate"
)

//go:embed dashboard.html
var dashboardHTML []byte

// validID matches session ids accepted by the API. Ids are single mux path
// segments (no slashes possible) and may not contain ".." (checked in
// validSessionID) so they can never escape the sessions root.
var validID = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func validSessionID(id string) bool {
	return validID.MatchString(id) && id != "." && !strings.Contains(id, "..")
}

// NewServer returns the dashboard handler for sessions stored under root.
// The API is unauthenticated: it is meant for local use only.
func NewServer(root string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		listSessions(w, r, root)
	})
	mux.HandleFunc("POST /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		createSession(w, r, root)
	})
	mux.HandleFunc("GET /api/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		s, ok := loadSession(w, r, root)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     s.State.DebateID,
			"config": s.Config,
			"state":  s.State,
		})
	})
	mux.HandleFunc("GET /api/sessions/{id}/transcript", func(w http.ResponseWriter, r *http.Request) {
		s, ok := loadSession(w, r, root)
		if !ok {
			return
		}
		subs, err := debate.AllSubmissions(s)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if subs == nil {
			subs = []debate.StoredSubmission{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"submissions": subs})
	})
	mux.HandleFunc("GET /api/sessions/{id}/evidence", func(w http.ResponseWriter, r *http.Request) {
		s, ok := loadSession(w, r, root)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, s.Ledger)
	})
	mux.HandleFunc("GET /api/sessions/{id}/verdict", func(w http.ResponseWriter, r *http.Request) {
		s, ok := loadSession(w, r, root)
		if !ok {
			return
		}
		// 200 with {"verdict": null} when no verdict has been computed yet.
		writeJSON(w, http.StatusOK, map[string]any{"verdict": s.State.Verdict})
	})
	mux.HandleFunc("POST /api/sessions/{id}/advance", func(w http.ResponseWriter, r *http.Request) {
		s, ok := loadSession(w, r, root)
		if !ok {
			return
		}
		if _, err := debate.Advance(s); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"phase":         s.State.Phase,
			"current_round": s.State.CurrentRound,
		})
	})
	mux.HandleFunc("GET /sessions/{id}/dashboard.html", func(w http.ResponseWriter, r *http.Request) {
		s, ok := loadSession(w, r, root)
		if !ok {
			return
		}
		html, err := Render(s)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	})
	mux.HandleFunc("GET /static/dashboard.html", serveIndex)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		serveIndex(w, r)
	})

	return mux
}

func serveIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(dashboardHTML)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// loadSession validates the {id} path segment and loads the session.
// It writes the error response itself; ok is false when the caller must
// return immediately.
func loadSession(w http.ResponseWriter, r *http.Request, root string) (*debate.Session, bool) {
	id := r.PathValue("id")
	if !validSessionID(id) {
		writeError(w, http.StatusBadRequest, "invalid session id")
		return nil, false
	}
	s, err := debate.LoadSession(filepath.Join(root, id))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeError(w, http.StatusNotFound, "session not found")
		} else {
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return nil, false
	}
	return s, true
}

type sessionListItem struct {
	ID           string `json:"id"`
	Motion       string `json:"motion"`
	Phase        string `json:"phase"`
	CurrentRound int    `json:"current_round"`
}

func listSessions(w http.ResponseWriter, _ *http.Request, root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeJSON(w, http.StatusOK, []sessionListItem{})
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := []sessionListItem{}
	for _, e := range entries {
		if !e.IsDir() || !validSessionID(e.Name()) {
			continue
		}
		s, err := debate.LoadSession(filepath.Join(root, e.Name()))
		if err != nil {
			continue // skip invalid/tampered sessions
		}
		items = append(items, sessionListItem{
			ID:           e.Name(),
			Motion:       s.Config.Motion,
			Phase:        s.State.Phase,
			CurrentRound: s.State.CurrentRound,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	writeJSON(w, http.StatusOK, items)
}

func createSession(w http.ResponseWriter, r *http.Request, root string) {
	var req struct {
		ID           string `json:"id"`
		Motion       string `json:"motion"`
		Rounds       int    `json:"rounds"`
		Rubric       string `json:"rubric"`
		Scope        string `json:"scope"`
		Instructions string `json:"instructions"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	req.Motion = strings.TrimSpace(req.Motion)
	if req.Motion == "" {
		writeError(w, http.StatusBadRequest, "motion is required")
		return
	}
	if req.Rounds != 0 && (req.Rounds < 1 || req.Rounds > 10) {
		writeError(w, http.StatusBadRequest, "rounds must be between 1 and 10")
		return
	}
	id := req.ID
	if id == "" {
		id = "debate-" + time.Now().UTC().Format("20060102-150405")
	}
	if !validSessionID(id) {
		writeError(w, http.StatusBadRequest, "invalid session id: use letters, digits, '.', '_', '-' only")
		return
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	dir := filepath.Join(root, id)
	// An existing session dir is a conflict; Create's own error is not
	// guaranteed to wrap fs.ErrExist, so detect the duplicate explicitly.
	if _, err := os.Stat(dir); err == nil {
		writeError(w, http.StatusConflict, fmt.Sprintf("session %q already exists", id))
		return
	}
	s, err := debate.Create(dir, req.Motion, debate.CreateOptions{
		Rounds:       req.Rounds,
		Rubric:       req.Rubric,
		Scope:        req.Scope,
		Instructions: req.Instructions,
	})
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			writeError(w, http.StatusConflict, fmt.Sprintf("session %q already exists", id))
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":    id,
		"phase": s.State.Phase,
	})
}
