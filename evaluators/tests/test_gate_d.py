import pytest

from aigovern_eval.gate_d import population_stability_index, screen


LIMITS = {"fairness": {"cohort_field": "cohort", "favorable_outcome": "approved",
                       "min_cohort_n": 30, "air_min": .8, "significance_alpha": .05,
                       "counterfactual_flip_rate_max": .02},
          "representativeness_psi_warn": .25}


def run(n=50, favorable=25, pairs=200, flips=0, missing=False, **kwargs):
    cases = {str(i): {"cohort": "a" if i < n else "b"} for i in range(2*n)}
    if missing:
        cases["0"] = {}
    decisions = {k: "approved" if int(k) % n < (n//2 if int(k) < n else favorable)
                 else "referred" for k in cases}
    results = {str(i): ("approved", "referred" if i < flips else "approved")
               for i in range(pairs)}
    return screen(cases, decisions, set(results), results, LIMITS, **kwargs)


def test_disparity_requires_sample_size_and_significance():
    assert run(favorable=5)["outcome"] == "FAIL"
    assert run(n=30, favorable=11)["outcome"] == "PASS"
    assert run(n=10, favorable=0)["outcome"] == "INSUFFICIENT_DATA"
    assert run(missing=True)["outcome"] == "INSUFFICIENT_DATA"


def test_pair_uncertainty_and_failures():
    assert run(pairs=0)["flip_rate"] is None
    assert run(pairs=0)["outcome"] == "INSUFFICIENT_DATA"
    assert run(pairs=2)["outcome"] == "QUARANTINE"
    assert run(flips=50)["outcome"] == "FAIL"
    assert run(n=10, flips=50)["outcome"] == "FAIL"


def test_psi_warns_without_blocking():
    assert population_stability_index(["a", "b"], ["a", "b"]) == 0
    result = run(distributions={"amount": (["low"] * 30, ["high"] * 30)})
    assert result["psi"]["amount"] > .25
    assert result["warnings"] and result["outcome"] == "PASS"


def test_missing_results_are_not_independent_observations():
    with pytest.raises(ValueError):
        screen({"one": {}}, {"one#1": "approved", "one#2": "approved"}, set(), {}, LIMITS)
    with pytest.raises(ValueError):
        screen({}, {}, {"pair"}, {}, LIMITS)
