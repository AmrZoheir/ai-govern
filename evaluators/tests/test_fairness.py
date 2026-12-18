from aigovern_eval.fairness import adverse_impact, counterfactual_flip_rate


def _records(cohort, n, approved):
    return [{"cohort": cohort, "decision": "approved" if i < approved else "declined"} for i in range(n)]


def test_equal_rates_give_air_of_one():
    r = adverse_impact(_records("a", 40, 20) + _records("b", 40, 20), "cohort", "approved")
    assert r.air == 1.0
    assert r.insufficient == []


def test_disparity_is_detected_and_significant():
    r = adverse_impact(_records("a", 100, 80) + _records("b", 100, 40), "cohort", "approved")
    assert r.air == 0.5
    assert r.p_value < 0.05


def test_small_cohorts_are_flagged():
    r = adverse_impact(_records("a", 10, 5) + _records("b", 40, 20), "cohort", "approved")
    assert r.insufficient == ["a"]


def test_flip_rate():
    assert counterfactual_flip_rate([("approved", "approved"), ("approved", "declined")]) == 0.5
