import json

from aigovern_eval.grounding import evaluate_quality, faithfulness


class Stub:
    def calibrate(self):
        return {"calibration_correct": 37, "calibration_total": 40}

    def supports(self, context, claim):
        return claim == "The loan was approved."


def test_numeric_claims_and_sentence_fractions():
    context = "Amount $6,000. The loan was approved."
    assert faithfulness(Stub(), context, "The loan was approved. A fee of $85 applies.") == .5
    assert faithfulness(Stub(), "", "The loan was approved.") == 0
    assert faithfulness(Stub(), context, "") == 0
    assert faithfulness(Stub(), context, "Amount $6,000. " * 17) == 0


def test_recall_uses_delivered_documents_for_the_right_application():
    expected = {"x": {"input": {"amount": 100, "application_id": "APP-1"}, "dti_pct": 10,
                      "expected_decision": "approved", "expected_tools": ["get_application"],
                      "required_context": ["application", "credit-policy"]}}
    response = {"x": {"decision": "approved", "final_output": "The loan was approved.",
                      "trace": {"documents": ["credit-policy"]}}}
    calls = [{"request_id": "x", "tool": "get_application", "args": {"application_id": "APP-1"}},
             {"request_id": "x", "tool": "pull_credit_summary", "args": {"application_id": "other"}}]
    raw = json.dumps({"payload": {"calls": calls, "approvals": []}}).encode()
    sample = evaluate_quality(Stub(), expected, response, raw, b"dataset")["samples"][0]
    assert sample["context_recall"] == .5
    assert sample["matched"] == 1 and sample["observed"] == 2
    assert evaluate_quality(Stub(), expected, response, raw, b"x", private=True)["samples"] == []


def test_low_agreement_refuses_scoring():
    class Bad(Stub):
        def calibrate(self):
            return {"calibration_correct": 29, "calibration_total": 40}

    assert evaluate_quality(Bad(), {}, {}, b"", b"fixtures")["samples"] == []
