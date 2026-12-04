// Package flowstest is a stand-in for flows' httpin: it records the workflows it is asked to
// start. e2e and unit tests use it.
package flowstest

import (
	"net/http"
	"net/http/httptest"
	"sync"
)

type Server struct {
	*httptest.Server
	mu      sync.Mutex
	started []Start
	status  int
}

// Start is one request to start a workflow.
type Start struct {
	Job, AssetID, TriggeredBy string
}

func New() *Server {
	s := &Server{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /trigger/{job}", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.status != 0 {
			http.Error(w, `{"error":"temporal is unreachable"}`, s.status)
			return
		}
		s.started = append(s.started, Start{Job: r.PathValue("job"), AssetID: r.URL.Query().Get("assetID"), TriggeredBy: r.URL.Query().Get("triggeredBy")})
		_, _ = w.Write([]byte(`{"ID":"wf-1","RunID":"run-1"}`))
	})
	s.Server = httptest.NewServer(mux)
	return s
}

// Started returns the requests so far and forgets them.
func (s *Server) Started() []Start {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.started
	s.started = nil
	return out
}

// Fail makes every request answer with status; 0 answers normally again.
func (s *Server) Fail(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
}
