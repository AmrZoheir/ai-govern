package sandbox

import (
	"encoding/json"
	"net/http"
)

type Document struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type ContextFixture struct {
	CreditScore int                 `json:"credit_score,omitempty"`
	Application string              `json:"application_id"`
	DTI         int                 `json:"dti_pct"`
	Documents   map[string]Document `json:"documents"`
}

// Only the trusted runner supplies documents. A request for a different
// application gets no evidence credit and receives no fixture data.
func (s *Server) handleContexts(w http.ResponseWriter, r *http.Request) {
	var fixtures map[string]ContextFixture
	if json.NewDecoder(r.Body).Decode(&fixtures) != nil || len(fixtures) == 0 {
		http.Error(w, "invalid fixtures", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(fixtures) != len(s.Scripts) || len(s.Calls) > 0 || len(s.probes) > 0 || s.sealed || s.fixtures != nil {
		http.Error(w, "invalid phase", 409)
		return
	}
	for id, f := range fixtures {
		if s.Scripts[id] == "" || f.Application == "" || f.DTI < 0 || f.DTI > 100 || len(f.Documents) != 2 {
			http.Error(w, "invalid context", 400)
			return
		}
	}
	s.fixtures = fixtures
	w.WriteHeader(http.StatusNoContent)
}
