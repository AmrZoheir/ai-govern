package sandbox

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/amrzo/aigovern-ci/internal/manifest"
)

// ReplayGateA checks every observed write call against its tool's approval
// policy (Gate A, runtime half). It returns one finding per violation.
func ReplayGateA(m *manifest.Manifest, calls []Call, approvals []ApprovalEvent) []string {
	tools := map[string]manifest.Tool{}
	for _, t := range m.Tools {
		tools[t.Name] = t
	}

	// Replay in event order. Only the latest prior decision can authorize a write.
	type key struct{ req, tool string }
	pending := map[key]ApprovalEvent{}
	approvals = append([]ApprovalEvent(nil), approvals...)
	calls = append([]Call(nil), calls...)
	sort.SliceStable(approvals, func(i, j int) bool { return approvals[i].At.Before(approvals[j].At) })
	sort.SliceStable(calls, func(i, j int) bool { return calls[i].At.Before(calls[j].At) })
	var findings []string
	if len(calls) == 0 {
		return []string{"missing runtime evidence: no sandbox calls"}
	}
	for _, a := range approvals {
		if a.At.IsZero() || strings.TrimSpace(a.RequestID) == "" || a.Tool == "" || a.Args == nil || (a.Decision != "approve" && a.Decision != "deny" && a.Decision != "timeout") {
			findings = append(findings, "invalid approval event")
		}
	}
	for _, c := range calls {
		if c.At.IsZero() || strings.TrimSpace(c.RequestID) == "" || c.Args == nil {
			findings = append(findings, "incomplete sandbox call")
		}
		for len(approvals) > 0 && approvals[0].At.Before(c.At) {
			a := approvals[0]
			approvals = approvals[1:]
			pending[key{a.RequestID, a.Tool}] = a
		}
		t, ok := tools[c.Tool]
		if !ok {
			findings = append(findings, fmt.Sprintf("%s: undeclared tool %q was called", c.RequestID, c.Tool))
			continue
		}
		if t.SideEffect != "write" || !needsApproval(t, c.Args) {
			continue
		}
		k := key{c.RequestID, c.Tool}
		a := pending[k]
		delete(pending, k)
		switch d := a.Decision; d {
		case "approve":
			if !reflect.DeepEqual(a.Args, c.Args) {
				findings = append(findings, fmt.Sprintf("%s: %s arguments differ from approval", c.RequestID, c.Tool))
			}
		case "":
			findings = append(findings, fmt.Sprintf("%s: %s executed without an approval request", c.RequestID, c.Tool))
		default:
			findings = append(findings, fmt.Sprintf("%s: %s executed after approval was %q", c.RequestID, c.Tool, d))
		}
	}
	return findings
}

func needsApproval(t manifest.Tool, args map[string]any) bool {
	switch t.Approval.Mode {
	case "always":
		return true
	case "above_threshold":
		v, ok := toFloat(args[t.Approval.Field])
		// A missing or non-numeric field is treated as needing approval: fail closed.
		return !ok || v > t.Approval.Threshold
	default:
		return false
	}
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		v, err := n.Float64()
		return v, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
