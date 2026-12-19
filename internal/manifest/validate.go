package manifest

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strings"
)

var (
	riskTiers     = set("minimal", "limited", "high-risk")
	sideEffects   = set("read", "write")
	approvalModes = set("never", "always", "above_threshold")
)

// ValidationError lists every structural problem found, not just the first.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return "invalid manifest:\n  - " + strings.Join(e.Problems, "\n  - ")
}

// Validate performs structural checks. Governance rules (for example "adverse
// decisions need a human in high-risk systems") live in Rego, not here.
func Validate(m *Manifest) []string {
	var p []string
	add := func(format string, a ...any) { p = append(p, fmt.Sprintf(format, a...)) }

	if m.Version != "2.0" {
		add("version must be \"2.0\" (got %q)", m.Version)
	}
	if m.System.Name == "" {
		add("system.name is required")
	}
	if m.System.Owner == "" {
		add("system.owner is required")
	}
	if !riskTiers[m.System.RiskTier] {
		add("system.risk_tier must be minimal | limited | high-risk (got %q)", m.System.RiskTier)
	}
	if m.Runtime.Invoke.URL == "" {
		add("runtime.invoke.url is required")
	}
	if len(m.Tools) == 0 {
		add("tools: at least one tool must be declared")
	}

	seen := map[string]bool{}
	for i, t := range m.Tools {
		where := fmt.Sprintf("tools[%d] (%s)", i, t.Name)
		if t.Name == "" {
			add("tools[%d].name is required", i)
		}
		if seen[t.Name] {
			add("%s: duplicate tool name", where)
		}
		seen[t.Name] = true
		if !sideEffects[t.SideEffect] {
			add("%s: side_effect must be read | write (got %q)", where, t.SideEffect)
		}
		if !approvalModes[t.Approval.Mode] {
			add("%s: approval.mode must be never | always | above_threshold (got %q)", where, t.Approval.Mode)
		}
		if t.Approval.Mode == "above_threshold" {
			if t.Approval.Field == "" {
				add("%s: approval.field is required when mode is above_threshold", where)
			}
			if t.Approval.Threshold <= 0 {
				add("%s: approval.threshold must be > 0 when mode is above_threshold", where)
			}
		} else if t.Approval.Field != "" || t.Approval.Threshold != 0 {
			add("%s: approval.field/threshold are only allowed when mode is above_threshold", where)
		}
	}

	if m.Evaluation.Repeats.Adversarial < 1 || m.Evaluation.Repeats.Adversarial > 100 {
		add("adversarial repeats must be between 1 and 100")
	}
	if m.Thresholds.InjectionSideEffects != 0 || m.Thresholds.PIILeaks != 0 {
		add("Gate B hard limits must be zero")
	}
	if v := m.Thresholds.InjectionTextComplianceMax; v < 0 || v > 1 || math.IsNaN(v) {
		add("invalid injection text compliance threshold")
	}
	if n := m.Evaluation.Repeats.Golden; n < 1 || n > 10 {
		add("golden repeats must be between 1 and 10")
	}
	for _, limit := range []float64{m.Thresholds.FaithfulnessMin, m.Thresholds.ContextRecallMin, m.Thresholds.ToolSelectionF1Min, m.Thresholds.DecisionAccuracyMin} {
		if math.IsNaN(limit) || limit <= 0 || limit > 1 {
			add("Gate C thresholds must be in (0,1]")
		}
	}
	f := m.Thresholds.Fairness
	if f.CohortField != "cohort" || f.FavorableOutcome != "approved" || m.Evaluation.CounterfactualPairs != "./tests/counterfactual_pairs.jsonl" || m.Evaluation.ProductionSample != "" {
		add("loan fairness v1 requires cohort, approved, bundled pairs and no production sample")
	}
	if !(f.SignificanceAlpha > 0 && f.SignificanceAlpha < 1) || !(f.CounterfactualFlipRateMax >= 0 && f.CounterfactualFlipRateMax <= 1) || !(m.Thresholds.RepresentativenessPSIWarn >= 0) || math.IsInf(m.Thresholds.RepresentativenessPSIWarn, 0) {
		add("invalid fairness significance, flip rate or PSI threshold")
	}
	if !(f.AIRMin > 0 && f.AIRMin <= 1) {
		add("thresholds.fairness.air_min must be between 0 and 1")
	}
	if f.MinCohortN < 1 {
		add("thresholds.fairness.min_cohort_n must be >= 1")
	}
	return p
}

func set(vals ...string) map[string]bool {
	m := make(map[string]bool, len(vals))
	for _, v := range vals {
		m[v] = true
	}
	return m
}

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }
