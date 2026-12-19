package regulatory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amrzo/aigovern-ci/internal/gateb"
	"github.com/amrzo/aigovern-ci/internal/gatec"
	"github.com/amrzo/aigovern-ci/internal/gated"
	"github.com/amrzo/aigovern-ci/internal/manifest"
	"github.com/amrzo/aigovern-ci/internal/report"
	"github.com/amrzo/aigovern-ci/internal/sandbox"
)

func TestProjection(t *testing.T) {
	run := &report.Run{RunID: "id", SignerSHA256: "key", EvidenceSHA256: "hash", Overall: report.Fail}
	for i, out := range []report.Outcome{report.Pass, report.Fail, report.Quarantine, report.Pass} {
		run.Gates = append(run.Gates, report.GateResult{Gate: string("ABCD"[i]) + ". test", Outcome: out, Findings: []string{"PRIVATE"}})
	}
	l := sandbox.Log{Calls: []sandbox.Call{{Tool: "PRIVATE"}}, Security: &gateb.Result{Leaks: 3}, Quality: &gatec.Result{Samples: []gatec.Sample{{Faith: 1, Correct: true}, {Recall: 1}}}, Fairness: &gated.Result{Flips: []int{2, 1, 1}, PSI: map[string]float64{"PRIVATE": 1}}}
	m := &manifest.Manifest{}
	dir := t.TempDir()
	read := func(ext string) string {
		data, err := os.ReadFile(filepath.Join(dir, "regulatory-evidence."+ext))
		if err != nil || strings.Contains(string(data), "PRIVATE") {
			t.Fatal("missing or unsafe report", err)
		}
		return string(data)
	}
	if err := Write(dir, run, m, l); err != nil {
		t.Fatal(err)
	}
	var r Report
	if err := json.Unmarshal([]byte(read("json")), &r); err != nil {
		t.Fatal(err)
	}
	md := read("md")
	if len(r.Gates) != 4 || !r.Verified || r.Digest != "hash" || r.Overall != report.Fail {
		t.Fatal(r)
	}
	for i, g := range r.Gates {
		if !g.Available || len(g.Paths) == 0 || g.Mapping == nil || g.Outcome != run.Gates[i].Outcome {
			t.Fatal(g)
		}
		for _, s := range []string{g.Mapping.EU, g.Mapping.NIST, g.Mapping.ISO, g.Mapping.Review, string(g.Outcome)} {
			if s == "" || !strings.Contains(md, s) {
				t.Fatal(g)
			}
		}
		if g.Metrics[[]string{"calls", "requests_with_leaks", "mean_faithfulness", "flips_total"}[i]] != []float64{1, 3, .5, 2}[i] {
			t.Fatal(g)
		}
	}
	l.Quality = nil
	if g := build(run, m, l).Gates[2]; g.Available || g.Mapping != nil || g.Metrics != nil {
		t.Fatal(g)
	}
	run.EvidenceSHA256 = ""
	if err := Write(dir, run, m, l); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read("json"), "\"mapping\"") || strings.Contains(read("json"), "metrics") || strings.Contains(read("md"), "MAP 3.5") {
		t.Fatal("stale attribution")
	}
}
