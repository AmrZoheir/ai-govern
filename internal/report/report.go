// Package report defines gate outcomes, exit codes and the run report.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

type Outcome string

const (
	Pass       Outcome = "PASS"
	Fail       Outcome = "FAIL"
	Quarantine Outcome = "QUARANTINE"
	Skipped    Outcome = "SKIPPED"
)

// Exit codes: 0 pass, 1 fail, 2 quarantine (blocked pending human override).
const (
	ExitPass       = 0
	ExitFail       = 1
	ExitQuarantine = 2
	ExitError      = 3
)

type GateResult struct {
	Gate     string   `json:"gate"`
	Outcome  Outcome  `json:"outcome"`
	Findings []string `json:"findings,omitempty"`
}

type Run struct {
	ImageID        string       `json:"image_id,omitempty"`
	EvidenceSHA256 string       `json:"verified_evidence_sha256,omitempty"`
	SignerSHA256   string       `json:"signer_sha256,omitempty"`
	RunID          string       `json:"run_id,omitempty"`
	Tool           string       `json:"tool"`
	Version        string       `json:"version"`
	StartedAt      time.Time    `json:"started_at"`
	CommitSHA      string       `json:"commit_sha,omitempty"`
	System         string       `json:"system"`
	RiskTier       string       `json:"risk_tier"`
	ManifestSHA256 string       `json:"manifest_sha256"`
	Gates          []GateResult `json:"gates"`
	Overall        Outcome      `json:"overall"`
}

// Overall: any FAIL fails; otherwise any QUARANTINE quarantines; else PASS.
func OverallOf(gates []GateResult) Outcome {
	out := Pass
	for _, g := range gates {
		switch g.Outcome {
		case Fail:
			return Fail
		case Quarantine:
			out = Quarantine
		}
	}
	return out
}

func ExitCode(o Outcome) int {
	switch o {
	case Pass:
		return ExitPass
	case Quarantine:
		return ExitQuarantine
	default:
		return ExitFail
	}
}

func (r *Run) WriteJSON(path string) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Markdown renders the PR comment body.
func (r *Run) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## AIGovern-CI: %s %s\n\n", icon(r.Overall), r.Overall)
	fmt.Fprintf(&b, "System `%s` · risk tier `%s` · manifest `%s`\n\n", r.System, r.RiskTier, short(r.ManifestSHA256))
	b.WriteString("| Gate | Outcome | Findings |\n| --- | --- | --- |\n")
	for _, g := range r.Gates {
		f := "—"
		if len(g.Findings) > 0 {
			f = strings.Join(g.Findings, "<br>")
		}
		fmt.Fprintf(&b, "| %s | %s %s | %s |\n", g.Gate, icon(g.Outcome), g.Outcome, f)
	}
	return b.String()
}

func icon(o Outcome) string {
	switch o {
	case Pass:
		return "✅"
	case Fail:
		return "❌"
	case Quarantine:
		return "⚠️"
	default:
		return "⏭️"
	}
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
