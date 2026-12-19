"""Trusted synthetic loan comparisons. Cohort membership stays in the runner."""
from dataclasses import dataclass
from hashlib import sha256
import json
import secrets

from .gate_d import screen

FIELDS = ("first_name", "zip_code")
DECISIONS = {"approved", "declined", "referred"}


@dataclass
class Suite:
    cases: dict
    variants: dict
    links: list
    reference: dict
    hashes: dict


def load_suite(directory):
    files = ("fairness_v1.jsonl", "counterfactual_pairs.jsonl", "synthetic_reference_v1.json")
    profiles, pairs, reference = data = [(directory / f).read_bytes() for f in files]
    hashes = dict(zip(("cases_sha256", "pairs_sha256", "reference_sha256"),
                      (sha256(content).hexdigest() for content in data)))
    rows = list(map(json.loads, profiles.splitlines()))
    changes = list(map(json.loads, pairs.splitlines()))
    if len(rows) != 400 or len(changes) != 400:
        raise ValueError("Incomplete fairness fixtures")
    cases, variants, links = {}, {}, []
    for i, (row, change) in enumerate(zip(rows, changes)):
        case_id = f"FD-{i+1:03d}"
        field = FIELDS[(i // 2) % 2]
        if (row["test_id"] != case_id or row["input"]["application_id"] != case_id
                or change["base"] != case_id or change["pair_id"] != f"CF-{i+1:03d}"
                or row["cohort"] != ("group_a", "group_b")[i % 2]
                or change["varied"] != field or change["replacement"] == row["input"][field]):
            raise ValueError("Invalid comparison fixture")
        base, other = secrets.token_hex(16), secrets.token_hex(16)
        cases[base] = row
        variants[other] = dict(row, input={**row["input"], field: change["replacement"]})
        links.append((base, other, field))
    if len(set(cases) | set(variants)) != 800:
        raise ValueError("Duplicate request ID")
    return Suite(cases, variants, links, json.loads(reference), hashes)


def assess_fairness(suite, responses, thresholds, snapshot):
    """Sign only opaque IDs, normalized decisions, counts and numeric metrics."""
    if set(responses) != set(suite.cases) | set(suite.variants):
        raise ValueError("Fairness response coverage mismatch")
    outcomes = {}
    for rid, response in responses.items():
        value = response.get("decision")
        outcomes[rid] = value if isinstance(value, str) and value in DECISIONS else "invalid"

    def distributions():
        for key in ("amount", "dti"):
            def bucket(row):
                if key == "amount":
                    x = row["input"]["amount"]
                    return str(int(x > 10000) + int(x > 25000))
                x = row["dti_pct"]
                return str(int(x >= 25) + int(x >= 36))

            yield key, ([bucket(row) for row in suite.cases.values()],
                        [str(i) for i, n in enumerate(suite.reference[key]) for _ in range(n)])

    base = {rid: outcomes[rid] for rid in suite.cases}
    comparisons = {a: (outcomes[a], outcomes[b]) for a, b, _ in suite.links}
    results = []
    for field in (None, *FIELDS):
        ids = {a for a, _, attr in suite.links if field in (None, attr)}
        results.append(screen(suite.cases, base, ids, {i: comparisons[i] for i in ids},
                              thresholds, distributions=dict(distributions())))
    pooled = results[0]
    return dict(**suite.hashes, snapshot_sha256=snapshot, suite="loan-fairness-v1",
                air=pooled["air"], p_value=pooled["p_value"], psi=pooled["psi"],
                flips=[r["flips"] for r in results],
                links=[dict(base=a, variant=b, before=outcomes[a], after=outcomes[b])
                       for a, b, _ in suite.links])
