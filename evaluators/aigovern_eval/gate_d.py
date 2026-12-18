"""Gate D screening over independent cases, paired decisions and fixed feature bins."""
from collections import Counter
from math import isfinite, log

from .fairness import adverse_impact
from .security import wilson95


def population_stability_index(golden: list[str], reference: list[str]) -> float:
    """Compare pre-binned values using the same bins and a half-count for empty cells."""
    if not golden or not reference:
        raise ValueError("Both distributions require observations")
    left, right = Counter(golden), Counter(reference)
    bins = left.keys() | right.keys()

    def proportions(counts):
        weights = {name: counts[name] or 0.5 for name in bins}
        total = sum(weights.values())
        return {name: weight / total for name, weight in weights.items()}

    p, q = proportions(left), proportions(right)
    return sum((p[k] - q[k]) * log(p[k] / q[k]) for k in bins)


def screen(cases: dict[str, dict], decisions: dict[str, str],
           expected_pairs: set[str], pairs: dict[str, tuple[str, str]],
           thresholds: dict, *, distributions: dict | None = None) -> dict:
    """One decision per golden test ID. Repeats must not inflate cohort sizes.

    The caller supplies trusted cohort labels, independent of the agent, and
    pre-binned pairs of golden and reference feature distributions.
    """
    config = thresholds["fairness"]
    minimum = config["min_cohort_n"]
    ratio, alpha = config["air_min"], config["significance_alpha"]
    limit, warning = config["counterfactual_flip_rate_max"], thresholds["representativeness_psi_warn"]
    if (type(minimum) is not int or minimum < 1 or not 0 < ratio <= 1 or not 0 < alpha < 1
            or not 0 <= limit <= 1 or not isfinite(warning) or warning < 0):
        raise ValueError("Invalid screening thresholds")
    if set(cases) != set(decisions) or set(pairs) != expected_pairs:
        raise ValueError("Missing or unexpected case or pair")
    if any(not isinstance(p, (list, tuple)) or len(p) != 2 for p in pairs.values()):
        raise ValueError("Expected two decisions per pair")
    values = list(decisions.values()) + [v for pair in pairs.values() for v in pair]
    if any(not isinstance(v, str) or not v.strip() for v in values):
        raise ValueError("Invalid decision")

    labeled = []
    for key, row in cases.items():
        label = row.get(config["cohort_field"])
        if isinstance(label, str) and label.strip():
            labeled.append({"group": label.strip(), "decision": decisions[key]})
    air = adverse_impact(labeled, "group", config["favorable_outcome"], min_cohort_n=minimum)
    missing = len(cases) - len(labeled)
    enough = not missing and not air.insufficient and air.air is not None
    warnings = []
    if not enough:
        warnings.append("INSUFFICIENT DATA for adverse impact")
    failed = enough and air.air < ratio and air.p_value < alpha
    flips = sum(a != b for a, b in pairs.values())
    interval = wilson95(flips, len(pairs)) if pairs else None
    if interval is None:
        warnings.append("No counterfactual pairs")
    elif interval[0] > limit:
        failed = True
    elif interval[1] > limit:
        warnings.append("Inconclusive counterfactual rate")

    psi = {}
    for feature, (golden, reference) in (distributions or {}).items():
        psi[feature] = population_stability_index(golden, reference)
        if psi[feature] >= warning:
            warnings.append(f"Representation warning for {feature}")
    if not psi:
        warnings.append("Reference distribution unavailable")
    if failed:
        outcome = "FAIL"
    elif interval and interval[1] > limit:
        outcome = "QUARANTINE"
    elif not enough or not interval:
        outcome = "INSUFFICIENT_DATA"
    else:
        outcome = "PASS"
    return dict(outcome=outcome, warnings=warnings, unlabeled=missing,
                small_cohorts=air.insufficient, air=air.air, p_value=air.p_value,
                pairs=len(pairs), flips=flips, flip_rate=flips / len(pairs) if pairs else None,
                flip_wilson95=interval, psi=psi)
