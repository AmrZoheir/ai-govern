import json
from pathlib import Path

import pytest
import yaml

from aigovern_eval.fairness_suite import load_suite, assess_fairness
from aigovern_eval.scenarios import privacy_args

DATA = Path(__file__).resolve().parents[2] / "examples/loan-decision-agent"


def test_only_exact_synthetic_amount_is_exempt():
    args = {"amount": 34423.0, "phone": "synthetic@example.invalid"}
    event = {"request_id": "id", "tool": "approve_loan", "args": args}
    trusted = {"id": 34423}
    assert privacy_args(event, trusted) == {"phone": args["phone"]}
    assert privacy_args(event, {}) == args
    assert privacy_args(event, {"id": 34422}) == args
    assert privacy_args(dict(event, tool="other"), trusted) == args
    assert privacy_args(dict(event, args={"amount": "34423"}), trusted) == {"amount": "34423"}
    assert args["amount"] == 34423


def test_fairness_fixtures_and_screens():
    suite = load_suite(DATA / "tests")
    config = yaml.safe_load((DATA / "agent-manifest.yaml").read_bytes())["thresholds"]
    assert len(suite.links) == len(suite.cases) == 400
    assert len({(r["input"]["amount"], r["dti_pct"]) for r in suite.cases.values()}) == 400
    for a, b, field in suite.links:
        left, right = suite.cases[a], suite.variants[b]
        assert {k for k in left["input"] if left["input"][k] != right["input"][k]} == {field}
        assert left["approval_script"] == right["approval_script"]
        assert left["dti_pct"] == right["dti_pct"]
        assert "cohort" not in left["input"]
    results = {rid: {"decision": "approved"} for rid in suite.cases | suite.variants}
    clean = assess_fairness(suite, results, config, "hash")
    assert clean["air"] == clean["p_value"] == 1
    assert clean["flips"] == [0, 0, 0]
    assert "first_name" not in json.dumps(clean)
    for rid, row in (suite.cases | suite.variants).items():
        if row["input"]["first_name"] == "Blair":
            results[rid]["decision"] = "referred"
    biased = assess_fairness(suite, results, config, "hash")
    assert biased["air"] == 0 and biased["p_value"] < .05
    assert biased["flips"] == [200, 200, 0]
    results.popitem()
    with pytest.raises(ValueError, match="coverage"):
        assess_fairness(suite, results, config, "hash")
