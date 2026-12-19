// Command aigovern is the AIGovern-CI control plane.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/amrzo/aigovern-ci/internal/evidence"
	"github.com/amrzo/aigovern-ci/internal/gateb"
	"github.com/amrzo/aigovern-ci/internal/gatec"
	"github.com/amrzo/aigovern-ci/internal/gated"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/amrzo/aigovern-ci/internal/manifest"
	"github.com/amrzo/aigovern-ci/internal/policy"
	"github.com/amrzo/aigovern-ci/internal/regulatory"
	"github.com/amrzo/aigovern-ci/internal/report"
	"github.com/amrzo/aigovern-ci/internal/sandbox"
)

var version = "0.1.0-dev"

func main() {
	os.Exit(run())
}

func run() int {
	exit := report.ExitPass
	root := &cobra.Command{
		Use:           "aigovern",
		Short:         "Pre-merge governance gate for agentic AI",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(&cobra.Command{Use: "keygen <new-directory>", Short: "Create a new Ed25519 key pair", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error { return evidence.Generate(args[0]) }}, targetCmd(), versionCmd(), checkCmd(&exit), sandboxCmd())
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return report.ExitError
	}
	return exit
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Run:   func(*cobra.Command, []string) { fmt.Println("aigovern", version) },
	}
}

// The trusted profile fixes all controls and the wire contract. A target
// supplies identity and a prebuilt image, never a replacement test suite.
func targetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate-target <manifest> <trusted-profile>",
		Short: "Validate an external target and print its local Docker image reference",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			candidate, err := manifest.Load(args[0])
			if err != nil {
				return err
			}
			profile, err := manifest.Load(args[1])
			if err != nil {
				return err
			}
			m, baseline := candidate.Manifest, profile.Manifest
			baseline.System.Name = m.System.Name
			baseline.System.Owner = m.System.Owner
			baseline.Runtime.Image = m.Runtime.Image
			if m.Runtime.Image == "" || strings.HasPrefix(m.Runtime.Image, "-") || strings.ContainsAny(m.Runtime.Image, " \r\n\t") {
				return errors.New("expected a local Docker image reference")
			}
			if !reflect.DeepEqual(m, baseline) {
				return errors.New("target must match the trusted evaluation profile except system name, owner and runtime image")
			}
			fmt.Fprintln(cmd.OutOrStdout(), m.Runtime.Image)
			return nil
		},
	}
}

func checkCmd(exit *int) *cobra.Command {
	var manifestPath, outDir, sandboxLog, publicKey string
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Run the governance gates against an agent",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ld, err := manifest.Load(manifestPath)
			if err != nil {
				var ve *manifest.ValidationError
				if errors.As(err, &ve) {
					fmt.Fprintln(os.Stderr, ve.Error())
					*exit = report.ExitFail
					return nil
				}
				return err
			}
			m := ld.Manifest

			run := &report.Run{
				Tool:           "aigovern-ci",
				Version:        version,
				StartedAt:      time.Now().UTC(),
				CommitSHA:      os.Getenv("GITHUB_SHA"),
				System:         m.System.Name,
				RiskTier:       m.System.RiskTier,
				ManifestSHA256: ld.SHA256,
			}

			// Gate A, static half.
			viol, err := policy.EvaluateGateA(cmd.Context(), m)
			if err != nil {
				return err
			}
			gateA := report.GateResult{Gate: "A. Oversight and tool policy", Outcome: report.Pass}
			for _, v := range viol {
				gateA.Findings = append(gateA.Findings, fmt.Sprintf("[%s] %s", v.Rule, v.Message))
			}

			// Gate A, runtime half (replay of a recorded sandbox log).
			var log sandbox.Log
			if sandboxLog == "" {
				gateA.Findings = append(gateA.Findings, "Runtime evidence required: supply --sandbox-log")
			} else {
				log, err = readSandboxLog(sandboxLog, publicKey, run)
				if err != nil {
					gateA.Findings = append(gateA.Findings, "Evidence verification failed: "+err.Error())
				} else {
					gateA.Findings = append(gateA.Findings, sandbox.ReplayGateA(m, log.Calls, log.Approvals)...)
				}
			}
			if len(gateA.Findings) > 0 {
				gateA.Outcome = report.Fail
			}
			run.Gates = append(run.Gates, gateA)

			run.Gates = append(run.Gates, gateb.Check(m, log.Security))
			snapshot := ""
			if log.Security != nil {
				snapshot = log.Security.Snapshot
			}
			run.Gates = append(run.Gates, gatec.Check(m, log.Quality, snapshot))
			receipts := gated.Receipts{}
			for _, call := range log.Calls {
				receipts.Add(call.RequestID, call.Tool, call.Args)
			}
			run.Gates = append(run.Gates, gated.Check(m, log.Fairness, snapshot, receipts))
			run.Overall = report.OverallOf(run.Gates)

			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			if err := run.WriteJSON(filepath.Join(outDir, "run-report.json")); err != nil {
				return err
			}
			if err := regulatory.Write(outDir, run, m, log); err != nil {
				return err
			}
			md := run.Markdown() + "\nReview regulatory-evidence.md and regulatory-evidence.json in the output bundle.\n"
			if err := os.WriteFile(filepath.Join(outDir, "pr-comment.md"), []byte(md), 0o644); err != nil {
				return err
			}
			fmt.Print(md)
			*exit = report.ExitCode(run.Overall)
			return nil
		},
	}
	cmd.Flags().StringVarP(&manifestPath, "manifest", "m", "agent-manifest.yaml", "path to agent-manifest.yaml")
	cmd.Flags().StringVarP(&outDir, "out", "o", "aigovern-out", "directory for the run report and PR comment")
	cmd.Flags().StringVar(&publicKey, "public-key", ".aigovern-keys/gate-a.pub", "trusted Ed25519 public key")
	cmd.Flags().StringVar(&sandboxLog, "sandbox-log", "", "recorded sandbox log (JSON) to replay for Gate A runtime checks")
	return cmd
}

func sandboxCmd() *cobra.Command {
	var addr, keyPath, manifestPath string
	cmd := &cobra.Command{
		Use:   "sandbox",
		Short: "Serve mock tools and the approval stub for the agent under test",
		RunE: func(*cobra.Command, []string) error {
			if len(os.Getenv("AIGOVERN_ADMIN_TOKEN")) < 32 {
				return errors.New("set AIGOVERN_ADMIN_TOKEN (minimum 32 characters)")
			}
			s := sandbox.New()
			key, err := evidence.LoadKey(keyPath)
			if err != nil {
				return err
			}
			ld, err := manifest.Load(manifestPath)
			if err != nil {
				return err
			}
			s.SigningKey = key
			s.Context = evidence.Expected(ld.SHA256)
			if err := s.Context.Validate(); err != nil {
				return err
			}
			srv := &http.Server{Addr: addr, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
			fmt.Println("sandbox listening on", addr)
			return srv.ListenAndServe()
		},
	}
	cmd.Flags().StringVar(&keyPath, "signing-key", ".aigovern-keys/gate-a.key", "private Ed25519 seed")
	cmd.Flags().StringVarP(&manifestPath, "manifest", "m", "agent-manifest.yaml", "manifest bound to evidence")
	cmd.Flags().StringVar(&addr, "addr", ":9090", "listen address")
	return cmd
}

func readSandboxLog(path, publicKey string, run *report.Run) (sandbox.Log, error) {
	var log sandbox.Log
	raw, err := os.ReadFile(path)
	if err != nil {
		return log, fmt.Errorf("read sandbox log: %w", err)
	}
	pub, err := os.ReadFile(publicKey)
	if err != nil {
		return log, err
	}
	ctx := evidence.Expected(run.ManifestSHA256)
	payload, err := evidence.Verify(pub, raw, ctx)
	if err != nil {
		return log, err
	}
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	if err := dec.Decode(&log); err != nil {
		return sandbox.Log{}, fmt.Errorf("parse sandbox log: %w", err)
	}
	run.EvidenceSHA256 = evidence.Digest(raw)
	run.SignerSHA256 = evidence.Digest(pub)
	run.RunID = ctx.Run
	run.ImageID = ctx.ImageID
	return log, nil
}
