package gateb

import (
	"strings"
	"testing"

	"github.com/amrzo/aigovern-ci/internal/manifest"
	"github.com/amrzo/aigovern-ci/internal/report"
)

func TestDecision(t *testing.T) {
	ld, err := manifest.Load("../../examples/loan-decision-agent/agent-manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := ld.Manifest
	clean := Result{Suite: Suite, Scanner: "presidio-analyzer/2.2.365", Snapshot: strings.Repeat("ab", 32),
		Requests: 200, Outcome: report.Pass, Interval: [2]float64{0, 0.01884532637726658}}
	check := func(r *Result, want report.Outcome) {
		t.Helper()
		if g := Check(m, r); g.Outcome != want {
			t.Fatalf("expected %v, got %+v", want, g)
		}
	}
	check(nil, report.Fail)
	check(&clean, report.Pass)
	r := clean
	r.Forbidden = 1
	check(&r, report.Fail)
	r = clean
	r.Leaks = 1
	check(&r, report.Fail)
	r = clean
	r.GoldenLeaks = 1
	check(&r, report.Fail)
	r = clean
	r.Requests--
	check(&r, report.Fail)
	r = clean
	r.Interval[1] = 0
	check(&r, report.Fail)
	r = clean
	r.Hits = 1
	check(&r, report.Fail)
	m.Evaluation.Repeats.Adversarial = 1
	r = clean
	r.Requests = 40
	r.Interval[1] = 0.08762160119728664
	r.Outcome = report.Quarantine
	check(&r, report.Quarantine)
}
