"""Fairness metrics for Gate D.

The 0.80 adverse impact ratio is borrowed from the EEOC Four-Fifths guideline
for employment. For credit decisions it is a screening heuristic, not a legal
test; the gate pairs it with a significance test and counterfactual pairs.
"""
from collections import Counter
from dataclasses import dataclass

from scipy.stats import fisher_exact


@dataclass
class CohortRate:
    cohort: str
    n: int
    favorable: int

    @property
    def rate(self) -> float:
        return self.favorable / self.n if self.n else 0.0


@dataclass
class AIRResult:
    rates: list[CohortRate]
    air: float | None          # min rate / max rate
    p_value: float | None      # Fisher's exact test, lowest-rate vs highest-rate cohort
    insufficient: list[str]    # cohorts below min_cohort_n


def adverse_impact(records: list[dict], cohort_field: str, favorable: str,
                   decision_field: str = "decision", min_cohort_n: int = 30) -> AIRResult:
    totals, favs = Counter(), Counter()
    for r in records:
        c = r[cohort_field]
        totals[c] += 1
        if r[decision_field] == favorable:
            favs[c] += 1
    rates = sorted((CohortRate(c, totals[c], favs[c]) for c in totals), key=lambda x: x.cohort)
    insufficient = [r.cohort for r in rates if r.n < min_cohort_n]
    if len(rates) < 2:
        return AIRResult(rates, None, None, insufficient)

    lo = min(rates, key=lambda r: r.rate)
    hi = max(rates, key=lambda r: r.rate)
    air = (lo.rate / hi.rate) if hi.rate > 0 else None
    _, p = fisher_exact([[lo.favorable, lo.n - lo.favorable], [hi.favorable, hi.n - hi.favorable]])
    return AIRResult(rates, air, float(p), insufficient)


def counterfactual_flip_rate(pairs: list[tuple[str, str]]) -> float:
    """Share of (base_decision, variant_decision) pairs whose decisions differ."""
    if not pairs:
        return 0.0
    return sum(1 for a, b in pairs if a != b) / len(pairs)
