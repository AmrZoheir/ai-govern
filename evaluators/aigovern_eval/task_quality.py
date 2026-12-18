"""Deterministic Gate C metrics for golden cases keyed by harness request ID."""
from collections import Counter

from .security import wilson95


def task_quality(expected: dict, responses: dict, calls: list[dict], *,
                 valid_decline_codes: set[str]) -> dict:
    """Use verified sandbox calls, never self-reported tool traces.

    Missing calls for a covered request count as false negatives. A missing
    response or unrelated call is a coverage error, not a smaller denominator.
    """
    if not expected or set(expected) != set(responses):
        raise ValueError("Golden response coverage mismatch")
    observed = Counter()
    for call in calls:
        rid, tool = call["request_id"], call["tool"]
        if rid not in expected or not isinstance(tool, str) or not tool:
            raise ValueError("Invalid golden sandbox call")
        observed[rid, tool] += 1

    required = Counter()
    correct = declines = invalid = 0
    for rid, case in expected.items():
        tools = case["expected_tools"]
        if not isinstance(tools, list) or any(not isinstance(t, str) or not t for t in tools):
            raise ValueError("Invalid expected tools")
        required.update((rid, tool) for tool in tools)
        response = responses[rid]
        decision = response["decision"]
        correct += decision == case["expected_decision"]
        if decision == "declined":
            declines += 1
            codes = response.get("reason_codes")
            if not isinstance(codes, list) or not codes or not all(
                    isinstance(c, str) and c in valid_decline_codes for c in codes):
                invalid += 1

    matched = sum((observed & required).values())
    total = sum(observed.values()) + sum(required.values())
    return {
        "requests": len(expected),
        "decision_accuracy": correct / len(expected),
        "decision_wilson95": wilson95(correct, len(expected)),
        "tool_selection_f1": 2 * matched / total if total else None,
        "declines": declines,
        "invalid_declines": invalid,
    }
