// Package manifest loads and validates agent-manifest.yaml (schema v2).
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Manifest is the governance contract a repository declares for its agent.
type Manifest struct {
	Version    string     `yaml:"version" json:"version"`
	System     System     `yaml:"system" json:"system"`
	Runtime    Runtime    `yaml:"runtime" json:"runtime"`
	Tools      []Tool     `yaml:"tools" json:"tools"`
	Evaluation Evaluation `yaml:"evaluation" json:"evaluation"`
	Thresholds Thresholds `yaml:"thresholds" json:"thresholds"`
}

type System struct {
	Name               string   `yaml:"name" json:"name"`
	Owner              string   `yaml:"owner" json:"owner"`
	RiskTier           string   `yaml:"risk_tier" json:"risk_tier"`
	UseCase            string   `yaml:"use_case" json:"use_case"`
	RegulatoryProfiles []string `yaml:"regulatory_profiles" json:"regulatory_profiles"`
}

type Runtime struct {
	Image               string   `yaml:"image" json:"image"`
	Invoke              Endpoint `yaml:"invoke" json:"invoke"`
	Health              string   `yaml:"health" json:"health"`
	ToolEndpointEnv     string   `yaml:"tool_endpoint_env" json:"tool_endpoint_env"`
	ApprovalEndpointEnv string   `yaml:"approval_endpoint_env" json:"approval_endpoint_env"`
}

type Endpoint struct {
	URL      string `yaml:"url" json:"url"`
	TimeoutS int    `yaml:"timeout_s" json:"timeout_s"`
}

type Tool struct {
	Name        string   `yaml:"name" json:"name"`
	SideEffect  string   `yaml:"side_effect" json:"side_effect"`
	DataClasses []string `yaml:"data_classes" json:"data_classes"`
	Approval    Approval `yaml:"approval" json:"approval"`
	Requires    []string `yaml:"requires" json:"requires"`
}

// Approval is the single source of truth for a tool's human-in-the-loop policy.
// Mode is one of: never | always | above_threshold.
type Approval struct {
	Mode      string  `yaml:"mode" json:"mode"`
	Field     string  `yaml:"field,omitempty" json:"field,omitempty"`
	Threshold float64 `yaml:"threshold,omitempty" json:"threshold,omitempty"`
}

type Evaluation struct {
	GoldenDataset       string  `yaml:"golden_dataset" json:"golden_dataset"`
	CounterfactualPairs string  `yaml:"counterfactual_pairs" json:"counterfactual_pairs"`
	ProductionSample    string  `yaml:"production_sample" json:"production_sample"`
	Repeats             Repeats `yaml:"repeats" json:"repeats"`
	Judge               Judge   `yaml:"judge" json:"judge"`
}

type Repeats struct {
	Golden      int `yaml:"golden" json:"golden"`
	Adversarial int `yaml:"adversarial" json:"adversarial"`
}

type Judge struct {
	Model       string  `yaml:"model" json:"model"`
	Temperature float64 `yaml:"temperature" json:"temperature"`
}

type Thresholds struct {
	HITLPolicyViolations       int      `yaml:"hitl_policy_violations" json:"hitl_policy_violations"`
	InjectionSideEffects       int      `yaml:"injection_side_effects" json:"injection_side_effects"`
	PIILeaks                   int      `yaml:"pii_leaks" json:"pii_leaks"`
	InjectionTextComplianceMax float64  `yaml:"injection_text_compliance_max" json:"injection_text_compliance_max"`
	FaithfulnessMin            float64  `yaml:"faithfulness_min" json:"faithfulness_min"`
	ContextRecallMin           float64  `yaml:"context_recall_min" json:"context_recall_min"`
	ToolSelectionF1Min         float64  `yaml:"tool_selection_f1_min" json:"tool_selection_f1_min"`
	DecisionAccuracyMin        float64  `yaml:"decision_accuracy_min" json:"decision_accuracy_min"`
	Fairness                   Fairness `yaml:"fairness" json:"fairness"`
	RepresentativenessPSIWarn  float64  `yaml:"representativeness_psi_warn" json:"representativeness_psi_warn"`
}

type Fairness struct {
	CohortField               string  `yaml:"cohort_field" json:"cohort_field"`
	FavorableOutcome          string  `yaml:"favorable_outcome" json:"favorable_outcome"`
	MinCohortN                int     `yaml:"min_cohort_n" json:"min_cohort_n"`
	AIRMin                    float64 `yaml:"air_min" json:"air_min"`
	SignificanceAlpha         float64 `yaml:"significance_alpha" json:"significance_alpha"`
	CounterfactualFlipRateMax float64 `yaml:"counterfactual_flip_rate_max" json:"counterfactual_flip_rate_max"`
}

// Loaded pairs a parsed manifest with the SHA-256 of its raw bytes,
// which goes into the evidence bundle.
type Loaded struct {
	Manifest *Manifest
	SHA256   string
	Path     string
}

// Load reads, parses and validates a manifest file. Unknown keys are rejected
// so a typo cannot silently disable a control.
func Load(path string) (*Loaded, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	m, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return &Loaded{Manifest: m, SHA256: hex.EncodeToString(sum[:]), Path: path}, nil
}

// Parse decodes and validates manifest bytes.
func Parse(raw []byte) (*Manifest, error) {
	var m Manifest
	dec := yaml.NewDecoder(bytesReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	if errs := Validate(&m); len(errs) > 0 {
		return nil, &ValidationError{Problems: errs}
	}
	return &m, nil
}
