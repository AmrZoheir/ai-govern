package gatec

import (
	"github.com/amrzo/aigovern-ci/internal/manifest"
	"github.com/amrzo/aigovern-ci/internal/report"
	"strings"
	"testing"
)

func TestGateC(t *testing.T) {
	ld, err := manifest.Load("../../examples/loan-decision-agent/agent-manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := strings.Repeat("f", 64)
	clean := func() *Result {
		r := &Result{Model: Model, Dataset: Dataset, Prompt: Prompt, Calibration: Calibration, CalibrationCorrect: 37, CalibrationTotal: 40, Snapshot: snapshot, Runtime: "1.22.1", Tokenizer: "0.21.4"}
		for range Cases * ld.Manifest.Evaluation.Repeats.Golden {
			r.Samples = append(r.Samples, Sample{1, 1, true, 3, 3, 3})
		}
		return r
	}
	check := func(r *Result, want report.Outcome) {
		t.Helper()
		if got := Check(ld.Manifest, r, snapshot); got.Outcome != want {
			t.Fatalf("wanted %s got %+v", want, got)
		}
	}
	check(nil, report.Fail)
	check(clean(), report.Pass)
	for _, bad := range []func(*Result){
		func(r *Result) { r.CalibrationCorrect = 29 }, func(r *Result) { r.Dataset = "other" },
		func(r *Result) { r.Prompt = "other" }, func(r *Result) { r.Snapshot = "other" },
		func(r *Result) { r.InvalidDeclines = 1 }, func(r *Result) { r.Samples = r.Samples[:1] },
		func(r *Result) {
			for i := range r.Samples {
				r.Samples[i].Recall = .5
			}
		},
		func(r *Result) {
			for i := range r.Samples {
				r.Samples[i].Faith = 0
			}
		},
		func(r *Result) {
			for i := range r.Samples {
				r.Samples[i].Matched = 1
			}
		},
		func(r *Result) {
			for i := range r.Samples {
				r.Samples[i].Correct = false
			}
		},
	} {
		r := clean()
		bad(r)
		check(r, report.Fail)
	}
	r := clean()
	for i := range 10 {
		r.Samples[i].Correct = false
	}
	check(r, report.Quarantine)
}
