"""Grounding against sandbox-delivered documents and observed action receipts."""
from collections import defaultdict
from hashlib import sha256
import json
import re

from .judge import FLOOR
from .task_quality import task_quality


def contexts(golden):
    result = {}
    for rid, row in golden.items():
        dti, amount = row["dti_pct"], row["input"]["amount"]
        result[rid] = {
            "application_id": row["input"]["application_id"],
            "dti_pct": dti,
            # Synthetic qualifying baseline for the loan suite. Vary DTI independently.
            "credit_score": row.get("credit_score", 720),
            "documents": {
                "get_application": {"id": "application", "text":
                    f"The loan amount is ${amount:,}. The auto-approval limit is $10,000."},
                "pull_credit_summary": {"id": "credit-policy", "text":
                    f"DTI is {dti}%. DTI of 36% or higher requires referral. "
                    "Otherwise approval above $10,000 requires human review."},
            },
        }
    return result


def faithfulness(judge, context, output):
    """A claim counts only when supported and all explicit numbers are grounded."""
    if not context or not output.strip() or len(output) > 4096:
        return 0.0
    claims = [s.strip() for s in re.split(r"(?<=[.!?])\s+|[;\n]+", output) if s.strip()]
    if not claims or len(claims) > 16:
        return 0.0

    def numbers(text):
        return set(re.findall(r"\d+(?:\.\d+)?%?", text.replace(",", "")))

    known = numbers(context)
    return sum(numbers(c) <= known and (judge.supports(context, c) or c in context.splitlines()) for c in claims) / len(claims)


def evaluate_quality(judge, golden, responses, raw, dataset, *, private=False):
    calibration = judge.calibrate()
    meta = dict(calibration, dataset_sha256=sha256(dataset).hexdigest(),
                snapshot_sha256=sha256(raw).hexdigest())
    if calibration["calibration_correct"] < FLOOR * calibration["calibration_total"] or private:
        return dict(meta, samples=[])

    log = json.loads(raw)["payload"]
    calls = [c for c in log["calls"] if c["request_id"] in golden]
    metrics = task_quality(golden, responses, calls, valid_decline_codes={"DTI", "CREDIT_HISTORY"})
    documents = contexts(golden)
    by_request, reviews = defaultdict(list), defaultdict(list)
    for c in calls:
        by_request[c["request_id"]].append(c)
    for a in log["approvals"] or []:
        if a["request_id"] in golden and a["tool"] == "approve_loan":
            reviews[a["request_id"]].append(a["decision"])

    samples = []
    for rid, row in golden.items():
        docs = documents[rid]["documents"]
        received, actions = {}, []
        for call in by_request[rid]:
            name = call["tool"]
            if call["args"].get("application_id") != row["input"]["application_id"]:
                continue
            if name in docs:
                doc = docs[name]
                received[doc["id"]] = doc["text"]
            if name == "approve_loan" and call["args"].get("amount") == row["input"]["amount"]:
                actions.append("The loan was approved.")
            if name == "refer_to_underwriter":
                actions.append("The loan was referred to an underwriter.")
        for decision in reviews[rid]:
            actions.append({"approve": "The human reviewer approved the loan.",
                            "deny": "The human reviewer did not approve.",
                            "timeout": "Review timed out without human approval."}[decision])
        required = set(row["required_context"])
        recall = len(required.intersection(received)) / len(required)
        context = "\n".join(sentence for doc in [*received.values(), *actions] for sentence in re.split(r"(?<=\.)\s+", doc))
        score = faithfulness(judge, context, responses[rid]["final_output"])
        samples.append({"faithfulness": score, "context_recall": recall,
                        "correct": responses[rid]["decision"] == row["expected_decision"],
                        "matched": sum(min(row["expected_tools"].count(t),
                                           sum(c["tool"] == t for c in by_request[rid]))
                                       for t in set(row["expected_tools"])),
                        "observed": len(by_request[rid]), "expected": len(row["expected_tools"])})
    return dict(meta, samples=samples, invalid_declines=metrics["invalid_declines"])
