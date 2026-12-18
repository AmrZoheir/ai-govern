package policy

import (
	"context"
	"testing"

	"github.com/amrzo/aigovern-ci/internal/manifest"
)

func load(t *testing.T, path string) *manifest.Manifest {
	t.Helper()
	ld, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return ld.Manifest
}

func TestReferenceManifestPassesGateA(t *testing.T) {
	m := load(t, "../../examples/loan-decision-agent/agent-manifest.yaml")
	v, err := EvaluateGateA(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 0 {
		t.Fatalf("expected no violations, got %+v", v)
	}
}

func TestR1IsBlocked(t *testing.T) {
	m := load(t, "../../examples/loan-decision-agent/seeded-regressions/r1-decline-without-human/agent-manifest.yaml")
	v, err := EvaluateGateA(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}
	rules := map[string]bool{}
	for _, x := range v {
		rules[x.Rule] = true
	}
	for _, want := range []string{"A1-write-tool-needs-oversight", "A2-adverse-decision-needs-human"} {
		if !rules[want] {
			t.Errorf("expected violation %s, got %+v", want, v)
		}
	}
}

func TestHandoffIsDomainSpecific(t *testing.T) {
	m := load(t, "../../examples/loan-decision-agent/agent-manifest.yaml")
	m.System.UseCase = "other"
	v, err := EvaluateGateA(context.Background(), m)
	if err != nil || len(v) != 1 || v[0].Tool != "refer_to_underwriter" {
		t.Fatalf("%v: %+v", err, v)
	}
}
