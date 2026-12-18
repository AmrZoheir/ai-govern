// Package gatec verifies the loan suite and recomputes metrics from signed observations.
package gatec

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

	"github.com/amrzo/aigovern-ci/internal/manifest"
	"github.com/amrzo/aigovern-ci/internal/report"
)

const (
	Model       = "Xenova/flan-t5-base@c6a1b98a4a35e1063d88edaceef4dc52cf3b2784"
	Dataset     = "b8674b4a15198c89456d47b798ce719a3f24143f5bc5c5d282a03336332e49d3"
	Prompt      = "05c5da030c36647845aac89026e4fa146b6faeb5896eff64320a68dfe375efbc"
	Calibration = "f8ba22a28be43b8160d962c57d27bc76dd5d450efd2e3fa25ca58a2e2d518df1"
	Cases       = 36
)

type Sample struct {
	Faith    float64 `json:"faithfulness"`
	Recall   float64 `json:"context_recall"`
	Correct  bool    `json:"correct"`
	Matched  int     `json:"matched"`
	Observed int     `json:"observed"`
	Expected int     `json:"expected"`
}
type Result struct {
	Model              string   `json:"model"`
	Runtime            string   `json:"runtime"`
	Tokenizer          string   `json:"tokenizer"`
	Dataset            string   `json:"dataset_sha256"`
	Prompt             string   `json:"prompt_sha256"`
	Calibration        string   `json:"calibration_sha256"`
	CalibrationCorrect int      `json:"calibration_correct"`
	CalibrationTotal   int      `json:"calibration_total"`
	Snapshot           string   `json:"snapshot_sha256"`
	InvalidDeclines    int      `json:"invalid_declines"`
	Samples            []Sample `json:"samples"`
}

func (r *Result) Pinned() bool {
	return r != nil && r.Model == Model && r.Dataset == Dataset && r.Prompt == Prompt && r.Calibration == Calibration &&
		r.Runtime == "1.22.1" && r.Tokenizer == "0.21.4" && r.CalibrationTotal == 40 && r.CalibrationCorrect >= 0 && r.CalibrationCorrect <= 40
}

func valid(x float64) bool { return x >= 0 && x <= 1 }

func wilson(p, n float64) (float64, float64) {
	const z = 1.959963984540054
	center := p*n + z*z/2
	width := z * math.Sqrt(n*p*(1-p)+z*z/4)
	return math.Max(0, (center-width)/(n+z*z)), math.Min(1, (center+width)/(n+z*z))
}

type totals struct {
	faith, recall              float64
	matched, tools, correct, n int
}

func (t *totals) add(x Sample) {
	t.faith += x.Faith
	t.recall += x.Recall
	t.matched += x.Matched
	t.tools += x.Expected + x.Observed
	if x.Correct {
		t.correct++
	}
	t.n++
}
func (t totals) values() [3]float64 {
	return [3]float64{t.faith / float64(t.n), t.recall / float64(t.n), 2 * float64(t.matched) / float64(t.tools)}
}

// Resample entire cases so repeated invocations stay together.
func bootstrap(samples []Sample, repeats int) [3][2]float64 {
	rng := rand.New(rand.NewPCG(37, 91))
	const draws = 2000
	var scores [3][draws]float64
	for i := 0; i < draws; i++ {
		var t totals
		for range Cases {
			start := rng.IntN(Cases) * repeats
			for _, s := range samples[start : start+repeats] {
				t.add(s)
			}
		}
		for j, x := range t.values() {
			scores[j][i] = x
		}
	}
	var intervals [3][2]float64
	for i := range scores {
		sort.Float64s(scores[i][:])
		intervals[i] = [2]float64{scores[i][49], scores[i][1949]}
	}
	return intervals
}

func Check(m *manifest.Manifest, r *Result, snapshot string) report.GateResult {
	g := report.GateResult{Gate: "C. Grounding and task quality", Outcome: report.Fail}
	reject := func(reason string) report.GateResult { g.Findings = append(g.Findings, reason); return g }
	if !r.Pinned() || r.Snapshot != snapshot || len(snapshot) != 64 || m.Evaluation.Judge.Model != Model || m.Evaluation.Judge.Temperature != 0 {
		return reject("Missing or untrusted judge, dataset or evidence")
	}
	g.Findings = append(g.Findings, fmt.Sprintf("Judge agreement %d/40", r.CalibrationCorrect))
	if r.CalibrationCorrect < 30 {
		return reject("Judge below 75% calibration floor")
	}
	repeats := m.Evaluation.Repeats.Golden
	if repeats < 1 || repeats > 10 || len(r.Samples) != Cases*repeats {
		return reject("Incomplete golden coverage")
	}
	if r.InvalidDeclines != 0 {
		return reject("Invalid decline reason codes")
	}
	var t totals
	for _, x := range r.Samples {
		if !valid(x.Faith) || !valid(x.Recall) || x.Expected != 3 || x.Observed < 0 || x.Observed > 10000 || x.Matched < 0 || x.Matched > min(x.Expected, x.Observed) {
			return reject("Invalid golden sample")
		}
		t.add(x)
	}
	g.Outcome = report.Pass
	measure := func(name string, score, low, high, limit float64) {
		g.Findings = append(g.Findings, fmt.Sprintf("%s %.2f%% [%.2f, %.2f], minimum %.2f%%", name, 100*score, 100*low, 100*high, 100*limit))
		if !valid(limit) || high < limit {
			g.Outcome = report.Fail
		} else if low < limit && g.Outcome == report.Pass {
			g.Outcome = report.Quarantine
		}
	}
	limits := m.Thresholds
	bounds := bootstrap(r.Samples, repeats)
	names := [3]string{"Faithfulness", "Context recall", "Tool F1"}
	mins := [3]float64{limits.FaithfulnessMin, limits.ContextRecallMin, limits.ToolSelectionF1Min}
	for i, score := range t.values() {
		measure(names[i], score, bounds[i][0], bounds[i][1], mins[i])
	}
	accuracy := float64(t.correct) / float64(t.n)
	lo, hi := wilson(accuracy, float64(t.n))
	measure("Decision accuracy", accuracy, lo, hi, limits.DecisionAccuracyMin)
	return g
}
