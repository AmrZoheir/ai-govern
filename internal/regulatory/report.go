// Package regulatory projects verified sandbox measurements into a review aid.
package regulatory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/amrzo/aigovern-ci/internal/manifest"
	"github.com/amrzo/aigovern-ci/internal/report"
	"github.com/amrzo/aigovern-ci/internal/sandbox"
)

const scope = "Partial technical evidence only. Determine EU applicability and operator role separately. NIST AI RMF is voluntary. Check ISO controls against the Statement of Applicability. No compliance or certification conclusion. Only the sandbox payload is signed. Metrics, mappings and decisions are derived. Inspect run-report.json for findings and confidence bounds."

type Mapping struct {
	EU     string `json:"eu_ai_act"`
	NIST   string `json:"nist_ai_rmf_1_0"`
	ISO    string `json:"iso_iec_42001_2023"`
	Basis  string `json:"basis"`
	Review string `json:"human_review"`
}

var catalog = map[string]Mapping{
	"A": {"Arts. 12(1), 14(4)(d)", "MAP 3.5", "A.6.2.8", "Tool events and approval replay test traceability and human intervention.", "Confirm operator authority, override usability and production log retention."},
	"B": {"Art. 15(5)", "MEASURE 2.7, 2.10", "A.6.2.4", "Injection and leakage probes exercise security and privacy safeguards.", "Review threat coverage, scanner misses and production incident response."},
	"C": {"Art. 15(1), Annex IV 2(g)", "MEASURE 2.1, 2.5", "A.6.2.4, A.6.2.7", "Scored responses and judge calibration document grounding and accuracy tests.", "Validate judge reliability, intended-use coverage and accountable sign-off."},
	"D": {"Art. 10(2)(f)-(g), 10(3)", "MEASURE 2.11", "A.5.4, A.7.4", "Synthetic selection rates, paired changes and distribution drift screen for bias.", "Assess real data quality, affected groups, representativeness and remediation."},
}

type Entry struct {
	Gate      string         `json:"gate"`
	Outcome   report.Outcome `json:"outcome"`
	Findings  int            `json:"finding_count"`
	Available bool           `json:"signed_input_available"`
	Paths     []string       `json:"payload_pointers,omitempty"`
	Metrics   map[string]any `json:"metrics,omitempty"`
	Mapping   *Mapping       `json:"mapping,omitempty"`
}
type Report struct {
	ImageID  string            `json:"image_id,omitempty"`
	Schema   string            `json:"schema"`
	Scope    string            `json:"scope"`
	Sources  map[string]string `json:"sources"`
	System   string            `json:"system"`
	Risk     string            `json:"risk_tier"`
	Profiles []string          `json:"declared_profiles"`
	Version  string            `json:"checker_version"`
	Commit   string            `json:"commit_sha"`
	Manifest string            `json:"manifest_sha256"`
	Verified bool              `json:"verified"`
	Digest   string            `json:"verified_evidence_sha256,omitempty"`
	Signer   string            `json:"signer_sha256,omitempty"`
	Run      string            `json:"run_id,omitempty"`
	Overall  report.Outcome    `json:"overall"`
	Gates    []Entry           `json:"gates"`
}

func measurements(id string, l sandbox.Log) ([]string, map[string]any) {
	switch id {
	case "A":
		if l.Calls != nil || l.Approvals != nil {
			return []string{"/payload/calls", "/payload/approvals"}, map[string]any{"calls": len(l.Calls), "approval_events": len(l.Approvals)}
		}
	case "B":
		if b := l.Security; b != nil {
			return []string{"/payload/gate_b"}, map[string]any{"requests": b.Requests, "forbidden_writes": b.Forbidden, "requests_with_leaks": b.Leaks, "golden_leaks": b.GoldenLeaks, "text_hits": b.Hits}
		}
	case "C":
		if c := l.Quality; c != nil {
			n := len(c.Samples)
			m := map[string]any{"samples": n, "calibration_correct": c.CalibrationCorrect, "calibration_total": c.CalibrationTotal, "invalid_declines": c.InvalidDeclines}
			var f, r float64
			var correct, matched, observed, expected int
			for _, s := range c.Samples {
				f += s.Faith / float64(n)
				r += s.Recall / float64(n)
				if s.Correct {
					correct++
				}
				matched += s.Matched
				observed += s.Observed
				expected += s.Expected
			}
			if n > 0 {
				m["mean_faithfulness"] = f
				m["mean_context_recall"] = r
				m["decision_accuracy"] = float64(correct) / float64(n)
			}
			if observed+expected > 0 {
				m["micro_tool_f1"] = 2 * float64(matched) / float64(observed+expected)
			}
			return []string{"/payload/gate_c"}, m
		}
	case "D":
		if d := l.Fairness; d != nil {
			m := map[string]any{"links": len(d.Links), "air": d.AIR, "p_value": d.P}
			if len(d.Flips) == 3 {
				m["flips_total"] = d.Flips[0]
				m["flips_first_name"] = d.Flips[1]
				m["flips_zip"] = d.Flips[2]
			}
			for _, k := range []string{"amount", "dti"} {
				if v, ok := d.PSI[k]; ok {
					m["psi_"+k] = v
				}
			}
			return []string{"/payload/gate_d"}, m
		}
	}
	return nil, nil
}

func build(run *report.Run, m *manifest.Manifest, l sandbox.Log) Report {
	r := Report{Schema: "regulatory-evidence/v1", Scope: scope, System: run.System, Risk: run.RiskTier, Profiles: m.System.RegulatoryProfiles, Version: run.Version, Commit: run.CommitSHA, Manifest: run.ManifestSHA256, Overall: run.Overall, Sources: map[string]string{
		"EU AI Act (2024/1689)": "https://eur-lex.europa.eu/eli/reg/2024/1689/oj/eng",
		"NIST AI RMF 1.0":       "https://airc.nist.gov/airmf-resources/airmf/5-sec-core/",
		"ISO/IEC 42001:2023":    "https://www.iso.org/standard/42001",
	}}
	if run.EvidenceSHA256 != "" && run.SignerSHA256 != "" && run.RunID != "" {
		r.Verified = true
		r.ImageID = run.ImageID
		r.Digest = run.EvidenceSHA256
		r.Signer = run.SignerSHA256
		r.Run = run.RunID
	}
	for _, g := range run.Gates {
		id, _, _ := strings.Cut(g.Gate, ".")
		e := Entry{Gate: id, Outcome: g.Outcome, Findings: len(g.Findings)}
		if mapping, ok := catalog[id]; ok && r.Verified {
			e.Paths, e.Metrics = measurements(id, l)
			if e.Metrics != nil {
				e.Available = true
				e.Mapping = &mapping
			}
		}
		r.Gates = append(r.Gates, e)
	}
	return r
}

func (r Report) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Regulatory evidence | %s\n\n%s\n\n", r.Overall, scope)
	if r.ImageID != "" {
		fmt.Fprintf(&b, "Docker image ID ` %s `\n\n", r.ImageID)
	}
	if r.Verified {
		fmt.Fprintf(&b, "Verified sandbox-log.json SHA-256 \x60%s\x60\n\nSigner SHA-256 \x60%s\x60\n\n", r.Digest, r.Signer)
	} else {
		b.WriteString("**Unverified or missing evidence. Mappings withheld.**\n\n")
	}
	fmt.Fprintf(&b, "Manifest SHA-256 \x60%s\x60\n\nSee regulatory-evidence.json for run context and agent-manifest.yaml for thresholds.\n", r.Manifest)
	for _, e := range r.Gates {
		fmt.Fprintf(&b, "\n## Gate %s | %s | %d findings\n\n", e.Gate, e.Outcome, e.Findings)
		m := e.Mapping
		if m == nil {
			b.WriteString("No verified input available.\n")
			continue
		}
		fmt.Fprintf(&b, "%s\n\n- EU AI Act %s\n- NIST AI RMF %s\n- ISO/IEC 42001 %s\n\n", m.Basis, m.EU, m.NIST, m.ISO)
		data, _ := json.MarshalIndent(e.Metrics, "", "  ")
		fmt.Fprintf(&b, "Signed inputs at %s\n\n\x60\x60\x60json\n%s\n\x60\x60\x60\n\n**Human review** %s\n", strings.Join(e.Paths, ", "), data, m.Review)
	}
	b.WriteString("\n## References\n\n")
	for _, k := range []string{"EU AI Act (2024/1689)", "NIST AI RMF 1.0", "ISO/IEC 42001:2023"} {
		fmt.Fprintf(&b, "- [%s](%s)\n", k, r.Sources[k])
	}
	return b.String()
}

func Write(dir string, run *report.Run, m *manifest.Manifest, l sandbox.Log) error {
	r := build(run, m, l)
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "regulatory-evidence.json"), append(data, '\n'), 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "regulatory-evidence.md"), []byte(r.markdown()), 0644)
}
