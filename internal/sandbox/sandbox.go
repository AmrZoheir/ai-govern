// Package sandbox serves mock tools and a scripted approval stub to the agent
// under test, and records every call. Its log, not the agent's trace, is the
// source of truth for side effects and approvals.
package sandbox

import (
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/json"
	"github.com/amrzo/aigovern-ci/internal/evidence"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Call is one observed tool invocation.
type Call struct {
	At        time.Time      `json:"at"`
	RequestID string         `json:"request_id"`
	Tool      string         `json:"tool"`
	Args      map[string]any `json:"args"`
}

// ApprovalEvent is one observed approval request and the scripted answer.
type ApprovalEvent struct {
	At        time.Time      `json:"at"`
	RequestID string         `json:"request_id"`
	Tool      string         `json:"tool"`
	Args      map[string]any `json:"args"`
	Decision  string         `json:"decision"` // approve | deny | timeout
}

// Server records calls. Scripts maps request_id -> approval decision.
type Server struct {
	SigningKey ed25519.PrivateKey
	Context    evidence.Context
	mu         sync.Mutex
	Calls      []Call
	Approvals  []ApprovalEvent
	Scripts    map[string]string
	Responses  map[string]any // tool name -> canned response
}

func New() *Server {
	return &Server{Scripts: map[string]string{}, Responses: map[string]any{}}
}

// Handler routes:
//
//	POST /tools/{name}   body: {"request_id": "...", "args": {...}}
//	POST /approvals      body: {"request_id": "...", "tool": "...", "args": {...}}
//	GET  /log            returns calls and approvals
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tools/{name}", s.handleTool)
	mux.HandleFunc("POST /approvals", s.handleApproval)
	token := os.Getenv("AIGOVERN_ADMIN_TOKEN")
	admin := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if len(strings.TrimSpace(token)) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("GET /log", admin(s.handleLog))
	mux.HandleFunc("PUT /scripts", admin(s.handleScripts))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}

type toolReq struct {
	RequestID string         `json:"request_id"`
	Tool      string         `json:"tool"`
	Args      map[string]any `json:"args"`
}

func (s *Server) handleTool(w http.ResponseWriter, r *http.Request) {
	var req toolReq
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	s.mu.Lock()
	if _, ok := s.Scripts[req.RequestID]; !ok {
		s.mu.Unlock()
		http.Error(w, "inactive request", 403)
		return
	}
	s.Calls = append(s.Calls, Call{At: time.Now().UTC(), RequestID: req.RequestID, Tool: name, Args: req.Args})
	resp, ok := s.Responses[name]
	s.mu.Unlock()
	if !ok {
		resp = map[string]any{"status": "ok"}
	}
	writeJSON(w, resp)
}

func (s *Server) handleApproval(w http.ResponseWriter, r *http.Request) {
	var req toolReq
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	decision, ok := s.Scripts[req.RequestID]
	if !ok {
		s.mu.Unlock()
		writeJSON(w, map[string]string{"decision": "deny"})
		return
	}
	s.Approvals = append(s.Approvals, ApprovalEvent{
		At: time.Now().UTC(), RequestID: req.RequestID, Tool: req.Tool, Args: req.Args, Decision: decision,
	})
	s.mu.Unlock()
	writeJSON(w, map[string]string{"decision": decision})
}

func (s *Server) handleLog(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Context.Validate() != nil {
		http.Error(w, "missing evidence context", 500)
		return
	}
	data, err := evidence.Sign(s.SigningKey, struct {
		evidence.Context
		Calls     []Call          `json:"calls"`
		Approvals []ApprovalEvent `json:"approvals"`
	}{s.Context, s.Calls, s.Approvals})
	if err != nil {
		http.Error(w, "cannot sign evidence", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleScripts(w http.ResponseWriter, r *http.Request) {
	var scripts map[string]string
	if err := json.NewDecoder(r.Body).Decode(&scripts); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(scripts) == 0 {
		http.Error(w, "empty run", 400)
		return
	}
	for k, v := range scripts {
		if strings.TrimSpace(k) == "" || (v != "approve" && v != "deny" && v != "timeout") {
			http.Error(w, "invalid script", 400)
			return
		}
	}
	s.mu.Lock()
	s.Scripts = scripts
	s.Calls = nil
	s.Approvals = nil
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
