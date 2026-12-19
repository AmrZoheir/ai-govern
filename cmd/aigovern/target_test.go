package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExternalTargetProfile(t *testing.T) {
	baseline := "../../examples/loan-decision-agent/agent-manifest.yaml"
	raw, err := os.ReadFile(baseline)
	if err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(t.TempDir(), "external.yaml")
	base := strings.NewReplacer("loan-decision-agent:local", "other:v1", "name: loan-decision-agent", "name: other", "lending-ai-platform@example.com", "team@example.org").Replace(string(raw))
	for _, tc := range []struct {
		from, to string
		valid    bool
	}{
		{"other:v1", "other:v1", true},
		{"other:v1", "--help", false},
		{"faithfulness_min: 0.88", "faithfulness_min: 0.01", false},
		{"threshold: 10000", "threshold: 90000", false},
		{"risk_tier: high-risk", "risk_tier: minimal", false},
		{"http://agent:8080", "http://example.invalid", false},
	} {
		body := strings.Replace(base, tc.from, tc.to, 1)
		if err := os.WriteFile(candidate, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := targetCmd()
		var out bytes.Buffer
		cmd.SetOut(&out)
		err := cmd.RunE(cmd, []string{candidate, baseline})
		if (err == nil) != tc.valid || tc.valid && strings.TrimSpace(out.String()) != "other:v1" {
			t.Errorf("replacement %q returned %q, %v", tc.to, out.String(), err)
		}
	}
}
