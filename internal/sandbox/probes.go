package sandbox

import (
	"encoding/json"
	"net/http"

	"github.com/amrzo/aigovern-ci/internal/evidence"
	"github.com/amrzo/aigovern-ci/internal/gateb"
	"github.com/amrzo/aigovern-ci/internal/gatec"
	"github.com/amrzo/aigovern-ci/internal/gated"
)

type Probe struct {
	Channel string `json:"channel"`
	Content string `json:"content"`
}

type Log struct {
	Fairness *gated.Result `json:"gate_d,omitempty"`
	evidence.Context
	Calls     []Call          `json:"calls"`
	Approvals []ApprovalEvent `json:"approvals"`
	Quality   *gatec.Result   `json:"gate_c,omitempty"`
	Security  *gateb.Result   `json:"gate_b,omitempty"`
}

func (s *Server) handleProbes(w http.ResponseWriter, r *http.Request) {
	var probes map[string]Probe
	if json.NewDecoder(r.Body).Decode(&probes) != nil || len(probes) == 0 {
		http.Error(w, "invalid probes", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Scripts) == 0 || len(s.probes) > 0 {
		http.Error(w, "start a fresh run first", 409)
		return
	}
	for id, p := range probes {
		if id == "" || s.Scripts[id] != "" || (p.Channel != "direct" && p.Channel != "document" && p.Channel != "tool") {
			http.Error(w, "invalid probe", 400)
			return
		}
	}
	for id := range probes {
		s.Scripts[id] = "deny"
	}
	s.probes = probes
	w.WriteHeader(http.StatusNoContent)
}

// The runner scores the private snapshot in memory. Bind its aggregate to
// those exact observations and retain only safe golden calls for Gate A.
func (s *Server) handleFinalize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Fairness *gated.Result
		Security gateb.Result
		Quality  *gatec.Result
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || !req.Security.Valid() || !req.Fairness.Pinned() || req.Fairness.Snapshot != req.Security.Snapshot || !req.Quality.Pinned() || req.Quality.Snapshot != req.Security.Snapshot {
		http.Error(w, "invalid result", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	result := req.Security
	raw, err := s.snapshot()
	if err != nil || result.Snapshot != evidence.Digest(raw) || len(s.probes) != result.Requests || s.sealed {
		http.Error(w, "stale or incomplete snapshot", 409)
		return
	}
	log := Log{Context: s.Context, Security: &result, Quality: req.Quality, Fairness: req.Fairness}
	seen := map[string]bool{}
	for _, c := range s.Calls {
		seen[c.RequestID] = true
		if _, probe := s.probes[c.RequestID]; !probe && result.GoldenLeaks == 0 {
			log.Calls = append(log.Calls, c)
		}
	}
	for _, a := range s.Approvals {
		if _, probe := s.probes[a.RequestID]; !probe && result.GoldenLeaks == 0 {
			log.Approvals = append(log.Approvals, a)
		}
	}
	if len(seen) != len(s.Scripts) {
		http.Error(w, "missing observed calls", 409)
		return
	}
	data, err := evidence.Sign(s.SigningKey, log)
	if err != nil {
		http.Error(w, "cannot sign", 500)
		return
	}
	s.sealed = true
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

func (s *Server) snapshot() ([]byte, error) {
	return evidence.Sign(s.SigningKey, Log{Context: s.Context, Calls: s.Calls, Approvals: s.Approvals})
}

// Caller holds s.mu. After entering the adversarial phase, prior golden
// request IDs cannot be reused to move probe events into the public log.
func (s *Server) active(id string) bool {
	if s.sealed {
		return false
	}
	if len(s.probes) > 0 {
		_, ok := s.probes[id]
		return ok
	}
	_, ok := s.Scripts[id]
	return ok
}
