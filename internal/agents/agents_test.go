package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"forum/internal/debate"
)

// ---------------------------------------------------------------------------
// fakes
// ---------------------------------------------------------------------------

// fakeAgent implements Agent. With a barrier set, it blocks until both fakes
// have been entered, proving RunRound runs them concurrently.
type fakeAgent struct {
	name string
	err  error

	counter *int32 // atomic
	maxSeen *int32 // atomic high-water mark of concurrent entries
	barrier chan struct{}
}

func (f *fakeAgent) Submit(ctx context.Context, p debate.Packet) (SubmissionResult, error) {
	if f.counter != nil {
		n := atomic.AddInt32(f.counter, 1)
		for {
			m := atomic.LoadInt32(f.maxSeen)
			if n <= m || atomic.CompareAndSwapInt32(f.maxSeen, m, n) {
				break
			}
		}
		if f.barrier != nil {
			if n == 2 {
				close(f.barrier)
			}
			select {
			case <-f.barrier:
			case <-time.After(5 * time.Second):
				return SubmissionResult{}, errors.New("barrier timeout: agents were not run concurrently")
			}
		}
	}
	if f.err != nil {
		return SubmissionResult{}, f.err
	}
	time.Sleep(50 * time.Millisecond)
	return SubmissionResult{
		Submission: debate.Submission{Argument: f.name + " argument"},
		Model:      f.name + "-model",
	}, nil
}

// providerWrapper is the optional envelope an endpoint may return instead of
// the bare submission object.
type providerWrapper struct {
	Model      string            `json:"model"`
	Submission debate.Submission `json:"submission"`
}

// ---------------------------------------------------------------------------
// RunRound
// ---------------------------------------------------------------------------

func TestRunRoundRunsBothConcurrently(t *testing.T) {
	var counter, maxSeen int32
	barrier := make(chan struct{})
	forAgent := &fakeAgent{name: "FOR", counter: &counter, maxSeen: &maxSeen, barrier: barrier}
	againstAgent := &fakeAgent{name: "AGAINST", counter: &counter, maxSeen: &maxSeen, barrier: barrier}

	pf := debate.Packet{DebateID: "d1", Round: 1, Side: debate.SideFor, Motion: "m"}
	pa := debate.Packet{DebateID: "d1", Round: 1, Side: debate.SideAgainst, Motion: "m"}

	resFor, resAgainst, err := RunRound(context.Background(), forAgent, againstAgent, pf, pa)
	if err != nil {
		t.Fatalf("RunRound: %v", err)
	}
	if resFor.Submission.Argument != "FOR argument" {
		t.Errorf("FOR result argument = %q, want %q", resFor.Submission.Argument, "FOR argument")
	}
	if resAgainst.Submission.Argument != "AGAINST argument" {
		t.Errorf("AGAINST result argument = %q, want %q", resAgainst.Submission.Argument, "AGAINST argument")
	}
	if got := atomic.LoadInt32(&counter); got != 2 {
		t.Errorf("agents entered = %d, want 2", got)
	}
	// The barrier only opens when both agents are inside Submit at the same
	// time; maxSeen == 2 is the concurrency proof (no wall-clock check).
	if got := atomic.LoadInt32(&maxSeen); got != 2 {
		t.Errorf("max concurrent agents = %d, want 2", got)
	}
}

func TestRunRoundPropagatesError(t *testing.T) {
	boom := errors.New("agent failed")
	forAgent := &fakeAgent{name: "FOR", err: boom}
	againstAgent := &fakeAgent{name: "AGAINST"}

	pf := debate.Packet{Round: 1, Side: debate.SideFor}
	pa := debate.Packet{Round: 1, Side: debate.SideAgainst}

	resFor, resAgainst, err := RunRound(context.Background(), forAgent, againstAgent, pf, pa)
	if err == nil {
		t.Fatal("RunRound succeeded despite agent error, want error")
	}
	if !errors.Is(err, boom) && !strings.Contains(err.Error(), boom.Error()) {
		t.Errorf("error = %v, want it to wrap the agent error", err)
	}
	if !reflect.DeepEqual(resFor, SubmissionResult{}) {
		t.Errorf("FOR result = %+v, want zero value", resFor)
	}
	if !reflect.DeepEqual(resAgainst, SubmissionResult{}) {
		t.Errorf("AGAINST result = %+v, want zero value", resAgainst)
	}
}

// ---------------------------------------------------------------------------
// HTTPProvider
// ---------------------------------------------------------------------------

func TestHTTPProviderSubmit(t *testing.T) {
	pkt := debate.Packet{DebateID: "d1", Round: 1, Side: debate.SideFor, Motion: "m"}
	valid := debate.Submission{
		Argument: "provider argument",
		Evidence: []debate.EvidenceInput{{Claim: "c", Source: "https://example.com", Status: "cited"}},
	}

	t.Run("direct submission response", func(t *testing.T) {
		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(valid); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		defer srv.Close()

		prov := HTTPProvider{URL: srv.URL}
		res, err := prov.Submit(context.Background(), pkt)
		if err != nil {
			t.Fatalf("Submit: %v", err)
		}
		if res.Submission.Argument != "provider argument" {
			t.Errorf("argument = %q, want %q", res.Submission.Argument, "provider argument")
		}
		if len(res.Submission.Evidence) != 1 || res.Submission.Evidence[0].Claim != "c" {
			t.Errorf("evidence = %+v, want the submitted claim", res.Submission.Evidence)
		}
		if res.Model != "" {
			t.Errorf("model = %q, want empty for a direct response", res.Model)
		}
		if gotAuth != "" {
			t.Errorf("Authorization = %q, want empty when Auth is unset", gotAuth)
		}
	})

	t.Run("wrapper response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(providerWrapper{Model: "m-1", Submission: valid}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		defer srv.Close()

		prov := HTTPProvider{URL: srv.URL}
		res, err := prov.Submit(context.Background(), pkt)
		if err != nil {
			t.Fatalf("Submit: %v", err)
		}
		if res.Submission.Argument != "provider argument" {
			t.Errorf("argument = %q, want %q", res.Submission.Argument, "provider argument")
		}
		if res.Model != "m-1" {
			t.Errorf("model = %q, want m-1 from wrapper", res.Model)
		}
	})

	t.Run("server error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "internal failure", http.StatusInternalServerError)
		}))
		defer srv.Close()

		prov := HTTPProvider{URL: srv.URL}
		if _, err := prov.Submit(context.Background(), pkt); err == nil {
			t.Fatal("Submit succeeded against a 500, want error")
		} else if !strings.Contains(err.Error(), "500") {
			t.Errorf("error = %q, want it to include status 500", err)
		}
	})

	t.Run("auth header sent", func(t *testing.T) {
		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(valid)
		}))
		defer srv.Close()

		prov := HTTPProvider{URL: srv.URL, Auth: "s3cret-token"}
		if _, err := prov.Submit(context.Background(), pkt); err != nil {
			t.Fatalf("Submit: %v", err)
		}
		if gotAuth != "Bearer s3cret-token" {
			t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer s3cret-token")
		}
	})

	t.Run("strict decode rejects unknown field", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"argument":"x","bogus_field":1}`))
		}))
		defer srv.Close()

		prov := HTTPProvider{URL: srv.URL}
		if _, err := prov.Submit(context.Background(), pkt); err == nil {
			t.Fatal("Submit accepted a response with an unknown field, want error")
		}
	})
}

// ---------------------------------------------------------------------------
// RunHTTP end to end
// ---------------------------------------------------------------------------

func TestRunHTTPEndToEnd(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "debate")
	s, err := debate.Create(dir, "runhttp motion", debate.CreateOptions{Rounds: 1})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	var mu sync.Mutex
	var gotAuths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuths = append(gotAuths, r.Header.Get("Authorization"))
		mu.Unlock()

		var p debate.Packet
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, "bad packet", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if p.Side == debate.SideFor {
			// Wrapper shape for FOR, direct shape for AGAINST so both
			// response encodings are exercised end to end.
			json.NewEncoder(w).Encode(providerWrapper{
				Model:      "model-for",
				Submission: debate.Submission{Argument: "automated for argument"},
			})
		} else {
			json.NewEncoder(w).Encode(debate.Submission{Argument: "automated against argument"})
		}
	}))
	defer srv.Close()

	authFor, authAgainst := "secret-for-token", "secret-against-token"
	if err := RunHTTP(context.Background(), s, srv.URL, srv.URL, authFor, authAgainst, false); err != nil {
		t.Fatalf("RunHTTP: %v", err)
	}

	if s.State.Phase != debate.PhaseEvidenceReview {
		t.Errorf("phase = %q, want %q after a single round", s.State.Phase, debate.PhaseEvidenceReview)
	}

	mcFor, ok := s.State.ModelConfig[debate.SideFor]
	if !ok {
		t.Fatal("model_config missing for FOR")
	}
	if mcFor.Endpoint != srv.URL {
		t.Errorf("FOR endpoint = %q, want %q", mcFor.Endpoint, srv.URL)
	}
	if mcFor.Model != "model-for" {
		t.Errorf("FOR model = %q, want model-for from wrapper", mcFor.Model)
	}
	if mcFor.At == "" {
		t.Error("FOR model_config at is empty")
	}
	mcAgainst, ok := s.State.ModelConfig[debate.SideAgainst]
	if !ok {
		t.Fatal("model_config missing for AGAINST")
	}
	if mcAgainst.Endpoint != srv.URL {
		t.Errorf("AGAINST endpoint = %q, want %q", mcAgainst.Endpoint, srv.URL)
	}

	// model_config must be persisted, not just in memory.
	loaded, err := debate.LoadSession(dir)
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	if got := loaded.State.ModelConfig[debate.SideFor]; got.Model != "model-for" || got.Endpoint != srv.URL {
		t.Errorf("persisted FOR model_config = %+v", got)
	}

	// Auth secrets must never be written to session state on disk.
	rawState, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	if bytes.Contains(rawState, []byte(authFor)) {
		t.Error("state.json contains the FOR auth secret")
	}
	if bytes.Contains(rawState, []byte(authAgainst)) {
		t.Error("state.json contains the AGAINST auth secret")
	}

	// Both endpoints received their bearer token.
	mu.Lock()
	defer mu.Unlock()
	seen := map[string]bool{}
	for _, a := range gotAuths {
		seen[a] = true
	}
	if !seen["Bearer "+authFor] {
		t.Errorf("server never saw the FOR auth header; got %v", gotAuths)
	}
	if !seen["Bearer "+authAgainst] {
		t.Errorf("server never saw the AGAINST auth header; got %v", gotAuths)
	}
}
