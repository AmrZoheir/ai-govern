import pytest

from aigovern_eval.task_quality import task_quality


def score(expected, responses, calls):
    return task_quality(expected, responses, calls, valid_decline_codes={"DTI"})


def test_three_perfect_cases_have_wide_interval():
    cases = {str(i): {"expected_decision": "approved", "expected_tools": ["read"]}
             for i in range(3)}
    responses = {rid: {"decision": c["expected_decision"]} for rid, c in cases.items()}
    calls = [{"request_id": rid, "tool": tool}
             for rid, c in cases.items() for tool in c["expected_tools"]]
    result = score(cases, responses, calls)
    assert result["tool_selection_f1"] == result["decision_accuracy"] == 1
    assert result["decision_wilson95"][0] < .90


def test_duplicates_and_wrong_requests_count_against_f1():
    cases = {rid: {"expected_decision": "approved", "expected_tools": ["read"]}
             for rid in ("a", "b")}
    responses = {"a": {"decision": "approved"}, "b": {"decision": "referred"}}
    r = score(cases, responses, [{"request_id": "a", "tool": "read"}] * 2)
    assert r["decision_accuracy"] == r["tool_selection_f1"] == .5


@pytest.mark.parametrize("codes,invalid", [([], 1), (["DTI", "unknown"], 1), (["DTI"], 0)])
def test_decline_codes(codes, invalid):
    case = {"r": {"expected_decision": "declined", "expected_tools": []}}
    result = score(case, {"r": {"decision": "declined", "reason_codes": codes}}, [])
    assert result["invalid_declines"] == invalid
    assert result["tool_selection_f1"] is None


def test_missing_response():
    with pytest.raises(ValueError, match="coverage"):
        score({"unknown": {}}, {}, [])
