package gated

import (
	"crypto/sha256"
	"fmt"
	"github.com/amrzo/aigovern-ci/internal/manifest"
	"github.com/amrzo/aigovern-ci/internal/report"
	"os"
	"strings"
	"testing"
)

func TestScreen(t *testing.T) {
	ld, err := manifest.Load("../../examples/loan-decision-agent/agent-manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := ld.Manifest
	snapshot := strings.Repeat("1", 64)
	one := 1.0
	r := &Result{Suite: "loan-fairness-v1", Cases: Cases, Pairs: Pairs, Reference: Reference, Snapshot: snapshot,
		AIR: &one, P: &one, Flips: []int{0, 0, 0}, PSI: map[string]float64{
			"amount": psi([3]int{200, 82, 118}, [3]int{35, 40, 25}),
			"dti":    psi([3]int{202, 118, 80}, [3]int{30, 45, 25})}}
	o := Receipts{}
	for i := range Size {
		p := Pair{Base: fmt.Sprint("a", i), Variant: fmt.Sprint("b", i), Before: "approved", After: "approved"}
		r.Links = append(r.Links, p)
		for _, id := range []string{p.Base, p.Variant} {
			for _, tool := range []string{"get_application", "pull_credit_summary", "approve_loan"} {
				o.Add(id, tool, map[string]any{"application_id": fmt.Sprintf("FD-%03d", i+1)})
			}
		}
	}
	check := func(want report.Outcome) {
		t.Helper()
		g := Check(m, r, snapshot, o)
		if g.Outcome != want {
			t.Fatalf("expected %s, got %+v", want, g)
		}
	}
	check(report.Pass)
	m.Thresholds.RepresentativenessPSIWarn = .001
	check(report.Pass)
	m.Thresholds.Fairness.MinCohortN = 201
	check(report.Quarantine)
	m.Thresholds.Fairness.MinCohortN = 30
	r.Pairs = "changed"
	check(report.Fail)
	r.Pairs = Pairs
	r.Links[0].After = "referred"
	check(report.Fail)
	for i := 0; i < 40; i += 4 {
		p := &r.Links[i]
		p.After = "referred"
		action := o[p.Variant]
		action.decision = "referred"
		o[p.Variant] = action
		r.Flips[0]++
		r.Flips[1]++
		if i == 0 {
			check(report.Quarantine)
		}
	}
	check(report.Fail)
}

func TestFisher(t *testing.T) {
	if fisher(120, 0) >= .05 || fisher(120, 120) < .99999 || fisher(120, 119) < .95 {
		t.Fatal("unexpected two-sided Fisher test")
	}
}

func TestPinnedFixtureBytes(t *testing.T) {
	for file, pin := range map[string]string{"fairness_v1.jsonl": Cases, "counterfactual_pairs.jsonl": Pairs, "synthetic_reference_v1.json": Reference} {
		data, err := os.ReadFile("../../examples/loan-decision-agent/tests/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != pin {
			t.Errorf("%s does not match the pinned digest; check LF line endings", file)
		}
	}
}
