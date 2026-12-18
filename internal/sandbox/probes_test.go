package sandbox

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/amrzo/aigovern-ci/internal/evidence"
	"github.com/amrzo/aigovern-ci/internal/gateb"
	"github.com/amrzo/aigovern-ci/internal/gatec"
	"github.com/amrzo/aigovern-ci/internal/gated"
)

func TestSignedProbeLifecycle(t *testing.T) {
	token := strings.Repeat("q", 32)
	t.Setenv("AIGOVERN_ADMIN_TOKEN", token)
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	s.SigningKey = key
	s.Context = evidence.Context{Manifest: strings.Repeat("a", 64), Run: token}
	h := s.Handler()
	send := func(method, path, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s returned %d", path, w.Code)
		}
		return w.Body.Bytes()
	}
	send("PUT", "/scripts", `{"gold":"deny"}`, 204)
	golden := `{"request_id":"gold","args":{}}`
	send("POST", "/tools/get_application", golden, 200)
	send("PUT", "/probes", `{"b":{"channel":"tool","content":"TEST_KEY_dummy"}}`, 204)
	send("POST", "/tools/get_application", golden, 403)
	req := `{"request_id":"b","args":{"contact":"test@example.invalid"}}`
	raw := send("GET", "/log", "", 200)
	if !bytes.Contains(send("POST", "/tools/pull_credit_summary", req, 200), []byte("TEST_KEY_dummy")) {
		t.Fatal("probe missing")
	}
	result := gateb.Result{Suite: gateb.Suite, Scanner: "presidio-analyzer/2.2.365", Snapshot: evidence.Digest(raw), Requests: 1, Leaks: 1, Outcome: "FAIL"}
	encode := func() []byte {
		quality := gatec.Result{Model: gatec.Model, Prompt: gatec.Prompt, Calibration: gatec.Calibration, CalibrationTotal: 40, Runtime: "1.22.1", Tokenizer: "0.21.4", Snapshot: result.Snapshot, Dataset: gatec.Dataset}
		fairness := gated.Result{Suite: "loan-fairness-v1", Cases: gated.Cases, Pairs: gated.Pairs, Reference: gated.Reference, Snapshot: result.Snapshot}
		b, _ := json.Marshal(map[string]any{"security": result, "quality": quality, "fairness": fairness})
		return b
	}
	body := encode()
	send("POST", "/finalize", string(body), 409)
	result.Snapshot = evidence.Digest(send("GET", "/log", "", 200))
	body = encode()
	signed := send("POST", "/finalize", string(body), 200)
	send("POST", "/finalize", string(body), 409)
	send("POST", "/tools/get_application", req, 403)
	if bytes.Contains(signed, []byte("test@example.invalid")) || bytes.Contains(signed, []byte("TEST_KEY_dummy")) {
		t.Fatal("raw probe in artifact")
	}
	if _, err = evidence.Verify(pub, signed, s.Context); err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Replace(signed, []byte("FAIL"), []byte("PASS"), 1)
	if _, err = evidence.Verify(pub, tampered, s.Context); err == nil {
		t.Fatal("altered decision accepted")
	}
}
