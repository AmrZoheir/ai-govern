package sandbox

import (
	"crypto/ed25519"
	"github.com/amrzo/aigovern-ci/internal/evidence"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSingleUseApproval(t *testing.T) {
	m := ref(t)
	args := map[string]any{"amount": 15000}
	c := Call{time.Unix(2, 0), "r", "approve_loan", args}
	a := ApprovalEvent{time.Unix(1, 0), "r", "approve_loan", args, "approve"}
	late := a
	late.At = time.Unix(3, 0)
	same := a
	same.At = c.At
	changed := a
	changed.Args = map[string]any{"amount": 12000}
	for _, tc := range []struct {
		name  string
		calls []Call
		event ApprovalEvent
		want  int
	}{
		{"empty", nil, a, 1}, {"valid", []Call{c}, a, 0}, {"late", []Call{c}, late, 1}, {"same time", []Call{c}, same, 1}, {"changed", []Call{c}, changed, 1}, {"reuse", []Call{c, c}, a, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if f := ReplayGateA(m, tc.calls, []ApprovalEvent{tc.event}); len(f) != tc.want {
				t.Fatal(f)
			}
		})
	}
}
func TestRunIsolation(t *testing.T) {
	token := strings.Repeat("x", 32)
	t.Setenv("AIGOVERN_ADMIN_TOKEN", token)
	s := New()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SigningKey = key
	s.Context = evidence.Context{Run: strings.Repeat("r", 16), Manifest: strings.Repeat("a", 64)}
	h := s.Handler()
	send := func(method, path, body, auth string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	send("PUT", "/scripts", `{"old":"approve"}`, "", 403)
	send("GET", "/log", "", "wrong", 403)
	send("PUT", "/scripts", `{"old":"approve"}`, token, 204)
	req := `{"request_id":"old","tool":"x","args":{}}`
	send("POST", "/tools/x", req, "", 200)
	if !strings.Contains(send("POST", "/approvals", req, "", 200), "approve") {
		t.Fatal("expected approval")
	}
	send("PUT", "/scripts", `{"new":"deny"}`, token, 204)
	if strings.Contains(send("GET", "/log", "", token, 200), "old") {
		t.Fatal("stale evidence")
	}
	if !strings.Contains(send("POST", "/approvals", req, "", 200), "deny") {
		t.Fatal("unknown request approved")
	}
	send("POST", "/tools/x", req, "", 403)
}

func TestEventOrderSurvivesClockRollback(t *testing.T) {
	s := New()
	prior := s.eventTime()
	s.lastEvent = prior.Add(time.Second)
	previous := s.lastEvent
	if !s.eventTime().After(previous) {
		t.Fatal("event time moved backwards")
	}
}
