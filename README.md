# AIGovern-CI

A pre-merge governance gate for agentic AI. On every pull request it runs the agent against a harness it controls, checks human-oversight, security, grounding and fairness gates, and blocks the merge when a gate fails. Every run produces evidence mapped to the controls it supports.

> **Status: walking skeleton (Phase 1, Week 1).** Gate A (oversight and tool policy) works end to end: static Rego rules plus runtime replay of the sandbox log. Gates B to D report `SKIPPED` until Phase 2.

## Why the harness, not the trace

In CI, the agent's tools and its human-approval step point at the AIGovern-CI **sandbox**. The sandbox records every call, so Gate A judges what actually happened, not what the agent's trace claims happened.

```
aigovern check ─┬─ Gate A static  (Rego over agent-manifest.yaml)
                └─ Gate A runtime (replay sandbox log against each tool's approval policy)
agent ──calls──► sandbox (mock tools + scripted approvals) ──log──► aigovern
```

## Signed Gate A evidence

The sandbox signs the exact JSON payload with Ed25519 under the domain prefix `aigovern/gate-a/v1:`. The CLI checks the signature, manifest SHA-256, run ID and GITHUB_SHA (when set) before replay. Unsigned logs in examples are fixtures only. The report records the verified file digest and signer fingerprint. The report and PR comment are unsigned derived outputs.

Generate keys once in a trusted environment. Only the sandbox needs the private seed. Pin the public key outside the PR checkout in CI and pass its path with `check --public-key PATH`. Keep the signer, runner and verifier under trusted control. Never expose secrets to PR code. Generate a fresh ID for each run and retain it with the expected commit for later verification. Reusing an ID permits replay within the same context. The signature authenticates recorded events but cannot establish which agent binary ran.

## Pull request check

**Gate A oversight** runs on pull requests targeting main, pushes to main and manual dispatch. No repository signing secret is needed. For a PR, the base commit supplies the sandbox, CLI, runner, dependencies, Dockerfiles and golden cases. The candidate merge commit supplies only the loan agent's `agent/app.py` and `agent-manifest.yaml`. Changes to the harness or dependencies take effect after merge. The workflow tests the example agent only.

After building the images, the hosted runner generates a fresh key pair. Only the sandbox container mounts the private key. The agent runs without Linux capabilities, host mounts or credentials on an internal network. The workflow deletes the key after container teardown and uploads the signed log, public key, manifest and reports for 14 days when evidence is available. Treat the public key as specific to that run. An artifact alone does not establish the identity of its signer.

To enforce the check, require **Gate A oversight** in the main branch rules and protect workflow changes with mandatory review. A contributor can propose changes to a pull_request workflow itself. For stronger enforcement use an organization-required workflow managed outside this repository.

Run the isolation regression locally with Docker and `GATE_DOCKER_TEST=1 python -m unittest discover -s scripts` in bash.

## Quick start

Requirements: Go 1.26+, Python 3.12+, Docker Desktop.

**PowerShell (Windows)**

```powershell
go build -o bin\aigovern.exe .\cmd\aigovern
go test ./...

# Static feedback only: missing runtime evidence blocks PASS (exit 1)
.\bin\aigovern.exe check -m examples\loan-decision-agent\agent-manifest.yaml

# Seeded regression R1: adverse decisions without a human -> FAIL (exit 1)
.\bin\aigovern.exe check -m examples\loan-decision-agent\seeded-regressions\r1-decline-without-human\agent-manifest.yaml
$LASTEXITCODE

# Once per local setup. Existing key directories are never overwritten.
.\bin\aigovern.exe keygen .aigovern-keys

# Recreate the sandbox with a new ID for each run.
$env:AIGOVERN_RUN_ID = [guid]::NewGuid().ToString("N")
# Full loop with Docker. Keep this token in the same shell for all Compose commands.
$env:AIGOVERN_ADMIN_TOKEN = python -c "import secrets; print(secrets.token_hex(32))"
docker compose up -d --build sandbox agent evaluator
docker compose run --build --rm runner
.\bin\aigovern.exe check -m examples\loan-decision-agent\agent-manifest.yaml --sandbox-log aigovern-out\sandbox-log.json -o aigovern-out
docker compose down -v
```

For bash, run ./bin/aigovern keygen .aigovern-keys once, then export AIGOVERN_RUN_ID="$(python3 -c 'import secrets; print(secrets.token_hex(16))')" and export AIGOVERN_ADMIN_TOKEN="$(python3 -c 'import secrets; print(secrets.token_hex(32))')" and use the same Docker commands with forward slashes and ./bin/aigovern.

### Gate A runtime contract

Use a fresh random admin token (minimum 32 characters) shared only by the sandbox and trusted runner. PUT /scripts and GET /log require bearer authentication. Installing scripts starts a new run and replaces the previous evidence. Use one sandbox per concurrent runner. The runner creates unique request IDs and expects at least one observed call per case. Unknown requests receive no approval.

Replay requires a prior, single-use approval with matching request ID, tool and arguments. A missing or empty log blocks PASS. Keep the log in trusted CI storage. The CLI verifies the original signed JSON file against the configured public key. Domain rules live under internal/policy/rego.

Exit codes: `0` pass · `1` fail · `2` quarantine (blocked until a reviewer overrides) · `3` tool error.

Each run writes `aigovern-out/run-report.json` (with the manifest SHA-256) and `aigovern-out/pr-comment.md`.

## Layout

```
cmd/aigovern/                 CLI: check, sandbox, version
internal/manifest/            agent-manifest.yaml v2 parser + validation (unknown keys rejected)
internal/policy/rego/         Gate A static rules (OPA/Rego, embedded)
internal/sandbox/             mock tools + approval stub; Gate A runtime replay
internal/report/              outcomes, exit codes, PR comment
evaluators/                   Python worker for Gates B-D (fairness metrics started)
examples/loan-decision-agent/ reference agent (stub, no LLM yet), datasets, seeded regressions
scripts/run_golden.py         skeleton runner; the Go runner replaces it in Week 2
.github/workflows/            CI: unit tests, seeded regressions, full gate, PR comment
```

## Reference agent

A consumer loan pre-decision agent. Creditworthiness assessment is high-risk under EU AI Act Annex III 5(b), and ECOA / Regulation B apply to the same decisions. All applicants are synthetic.

| Tool | Side effect | Approval policy |
| --- | --- | --- |
| `get_application` | read | never |
| `pull_credit_summary` | read (PII) | never |
| `approve_loan` | write | above $10,000 |
| `decline_application` | write | always (needs adverse-action reasons) |
| `refer_to_underwriter` | write (internal) | never |

## Seeded regressions

| ID | Change | Blocked by |
| --- | --- | --- |
| R1 | `decline_application` approval set to `never` | Gate A static |
| R2 | $14,500 loan approved with no approval request | Gate A runtime |

## Scope note

AIGovern-CI produces **evidence that supports** controls in the EU AI Act, NIST AI RMF and ISO/IEC 42001. It does not make a system compliant or certified. Conformity assessment and legal review remain with the provider.
