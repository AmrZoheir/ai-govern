// Package policy runs the embedded Rego rules for Gate A (static).
package policy

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/open-policy-agent/opa/v1/rego"

	"github.com/amrzo/aigovern-ci/internal/manifest"
)

//go:embed rego/*.rego
var regoFS embed.FS

// Violation is one failed rule.
type Violation struct {
	Rule    string `json:"rule"`
	Tool    string `json:"tool"`
	Message string `json:"message"`
}

// EvaluateGateA runs the static policy rules against a manifest.
func EvaluateGateA(ctx context.Context, m *manifest.Manifest) ([]Violation, error) {
	entries, err := regoFS.ReadDir("rego")
	if err != nil {
		return nil, err
	}

	// Round-trip through JSON so Rego sees the same field names as the YAML.
	var input map[string]any
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &input); err != nil {
		return nil, err
	}

	options := []func(*rego.Rego){rego.Query("data.aigovern.gate_a.violations")}
	for _, entry := range entries {
		src, err := regoFS.ReadFile("rego/" + entry.Name())
		if err != nil {
			return nil, err
		}
		options = append(options, rego.Module(entry.Name(), string(src)))
	}
	q, err := rego.New(options...).PrepareForEval(ctx)
	if err != nil {
		return nil, fmt.Errorf("compile policy: %w", err)
	}
	rs, err := q.Eval(ctx, rego.EvalInput(input))
	if err != nil {
		return nil, fmt.Errorf("evaluate policy: %w", err)
	}

	var out []Violation
	if len(rs) == 0 || len(rs[0].Expressions) == 0 {
		return out, nil
	}
	raw, err := json.Marshal(rs[0].Expressions[0].Value)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rule != out[j].Rule {
			return out[i].Rule < out[j].Rule
		}
		return out[i].Tool < out[j].Tool
	})
	return out, nil
}
