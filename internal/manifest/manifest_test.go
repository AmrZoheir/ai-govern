package manifest

import (
	"strings"
	"testing"
)

func TestLoadReferenceManifest(t *testing.T) {
	ld, err := Load("../../examples/loan-decision-agent/agent-manifest.yaml")
	if err != nil {
		t.Fatalf("reference manifest should load: %v", err)
	}
	if ld.Manifest.System.RiskTier != "high-risk" {
		t.Errorf("risk tier = %q", ld.Manifest.System.RiskTier)
	}
	if len(ld.SHA256) != 64 {
		t.Errorf("expected a sha256 hex digest, got %q", ld.SHA256)
	}
}

func TestRejectsConflictingApproval(t *testing.T) {
	raw := []byte(`
version: "2.0"
system: {name: x, owner: o, risk_tier: high-risk}
runtime: {invoke: {url: http://a}}
tools:
  - name: pay
    side_effect: write
    approval: {mode: always, field: amount, threshold: 500}
`)
	_, err := Parse(raw)
	if err == nil || !strings.Contains(err.Error(), "only allowed when mode is above_threshold") {
		t.Fatalf("expected conflicting-approval error, got %v", err)
	}
}

func TestRejectsUnknownKeys(t *testing.T) {
	raw := []byte(`
version: "2.0"
system: {name: x, owner: o, risk_tier: high-risk}
runtime: {invoke: {url: http://a}}
tools:
  - name: pay
    side_effect: write
    requires_hitl: false
    approval: {mode: always}
`)
	if _, err := Parse(raw); err == nil {
		t.Fatal("unknown key requires_hitl should be rejected")
	}
}
