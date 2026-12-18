"""Evaluator service. Gates B and C are stubs until Phase 2."""
from fastapi import FastAPI
from pydantic import BaseModel

from .fairness import adverse_impact

app = FastAPI(title="aigovern-ci evaluator")


class FairnessRequest(BaseModel):
    records: list[dict]
    cohort_field: str = "cohort"
    favorable: str = "approved"
    min_cohort_n: int = 30


@app.get("/health")
def health() -> dict:
    return {"status": "ok"}


@app.post("/v1/fairness/adverse-impact")
def fairness(req: FairnessRequest) -> dict:
    r = adverse_impact(req.records, req.cohort_field, req.favorable, min_cohort_n=req.min_cohort_n)
    return {
        "air": r.air,
        "p_value": r.p_value,
        "insufficient_cohorts": r.insufficient,
        "rates": [{"cohort": c.cohort, "n": c.n, "favorable": c.favorable, "rate": c.rate} for c in r.rates],
    }
