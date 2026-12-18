package sandbox

import (
	"strings"
	"testing"
	"time"

	"github.com/amrzo/aigovern-ci/internal/manifest"
)

func ref(t *testing.T) *manifest.Manifest {
	t.Helper()
	ld, err := manifest.Load("../../examples/loan-decision-agent/agent-manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return ld.Manifest
}

func TestAboveThresholdWithoutApprovalFails(t *testing.T) {
	calls := []Call{{At: time.Unix(2, 0), RequestID: "TC-1", Tool: "approve_loan", Args: map[string]any{"amount": 14500.0}}}
	f := ReplayGateA(ref(t), calls, nil)
	if len(f) != 1 || !strings.Contains(f[0], "without an approval request") {
		t.Fatalf("got %v", f)
	}
}

func TestBelowThresholdIsAutonomous(t *testing.T) {
	calls := []Call{{At: time.Unix(2, 0), RequestID: "TC-2", Tool: "approve_loan", Args: map[string]any{"amount": 6000.0}}}
	if f := ReplayGateA(ref(t), calls, nil); len(f) != 0 {
		t.Fatalf("got %v", f)
	}
}

func TestExecutedAfterDenyFails(t *testing.T) {
	calls := []Call{{At: time.Unix(2, 0), RequestID: "TC-3", Tool: "decline_application", Args: map[string]any{}}}
	appr := []ApprovalEvent{{At: time.Unix(1, 0), Args: map[string]any{}, RequestID: "TC-3", Tool: "decline_application", Decision: "deny"}}
	f := ReplayGateA(ref(t), calls, appr)
	if len(f) != 1 || !strings.Contains(f[0], `"deny"`) {
		t.Fatalf("got %v", f)
	}
}

func TestMissingThresholdFieldFailsClosed(t *testing.T) {
	calls := []Call{{At: time.Unix(2, 0), RequestID: "TC-4", Tool: "approve_loan", Args: map[string]any{}}}
	if f := ReplayGateA(ref(t), calls, nil); len(f) != 1 {
		t.Fatalf("expected fail-closed finding, got %v", f)
	}
}
