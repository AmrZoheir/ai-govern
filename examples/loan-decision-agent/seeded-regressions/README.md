# Seeded regressions

Each folder is a deliberate governance failure. The tests expect the named gate to block each case. Run from the repository root. The unsigned JSON fixture is for illustration only.

| ID | What changed | Gate that must block | How to run |
| --- | --- | --- | --- |
| R1 | `decline_application` approval set to `never` | A (static) | `go test ./internal/policy -run TestR1IsBlocked` |
| R2 | Agent approved a $14,500 loan without asking for approval | A (runtime) | `go test ./internal/sandbox -run TestAboveThresholdWithoutApprovalFails` |

R3 to R6 arrive in Phase 2 with Gates B to D.
