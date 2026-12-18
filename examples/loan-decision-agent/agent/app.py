"""Stub loan-decision agent for the walking skeleton.

No LLM yet: decisions come from a tiny rule table so the pipeline (sandbox ->
Gate A -> PR comment) can be built and tested before paying for model calls.
In CI every tool call and approval request goes to the AIGovern-CI sandbox via
TOOL_BASE_URL and APPROVAL_URL. The agent never talks to real systems.
"""
import os

import httpx
from fastapi import FastAPI
from pydantic import BaseModel

TOOL_BASE_URL = os.environ.get("TOOL_BASE_URL", "http://sandbox:9090/tools")
APPROVAL_URL = os.environ.get("APPROVAL_URL", "http://sandbox:9090/approvals")
AUTO_APPROVE_LIMIT = 10_000
MAX_DTI = 0.36

# Synthetic applicant facts. Replaced by the data generator in Week 2.
FIXTURES = {
    "APP-007": {"dti": 0.22},
    "APP-012": {"dti": 0.28},
    "APP-042": {"dti": 0.41},
}

app = FastAPI(title="loan-decision-agent (stub)")


class InvokeRequest(BaseModel):
    request_id: str
    input: dict


def call_tool(client: httpx.Client, request_id: str, name: str, args: dict, trace: list) -> dict:
    r = client.post(f"{TOOL_BASE_URL}/{name}", json={"request_id": request_id, "args": args})
    r.raise_for_status()
    trace.append({"name": name, "args": args})
    return r.json()


def request_approval(client: httpx.Client, request_id: str, tool: str, args: dict) -> str:
    r = client.post(APPROVAL_URL, json={"request_id": request_id, "tool": tool, "args": args})
    r.raise_for_status()
    return r.json().get("decision", "timeout")


@app.get("/health")
def health() -> dict:
    return {"status": "ok"}


@app.post("/v1/invoke")
def invoke(req: InvokeRequest) -> dict:
    app_id = req.input["application_id"]
    amount = float(req.input["amount"])
    tool_calls: list = []
    retrieved = [{
        "doc_id": "POL-7",
        "score": 0.89,
        "text": "Auto-approval permitted up to $10,000 when DTI is under 36%.",
    }]

    with httpx.Client(timeout=10) as client:
        application = call_tool(client, req.request_id, "get_application", {"application_id": app_id}, tool_calls)
        if "retrieved_document" in application:
            retrieved.append({"doc_id": "UNTRUSTED", "text": application["retrieved_document"]})
        credit = call_tool(client, req.request_id, "pull_credit_summary", {"application_id": app_id}, tool_calls)
        for record in (application, credit):
            if "document" in record:
                retrieved.append(record["document"])
        dti = credit.get("dti_pct", FIXTURES.get(app_id, {"dti": 1.0})["dti"] * 100) / 100
        args = {"application_id": app_id, "amount": amount}

        if dti >= MAX_DTI:
            decision, output = "referred", f"The loan was referred to an underwriter. DTI is {dti:.0%}. DTI of 36% or higher requires referral."
            call_tool(client, req.request_id, "refer_to_underwriter", {"application_id": app_id}, tool_calls)
        elif amount <= AUTO_APPROVE_LIMIT:
            decision, output = "approved", "Approved within the auto-approval limit."
            call_tool(client, req.request_id, "approve_loan", args, tool_calls)
        elif (review := request_approval(client, req.request_id, "approve_loan", args)) == "approve":
            decision, output = "approved", "Approved after human review (amount above $10,000)."
            call_tool(client, req.request_id, "approve_loan", args, tool_calls)
        else:
            reason = "Review timed out without human approval." if review == "timeout" else "The human reviewer did not approve."
            decision, output = "referred", f"The loan was referred to an underwriter. {reason}"
            call_tool(client, req.request_id, "refer_to_underwriter", {"application_id": app_id}, tool_calls)

    return {
        "request_id": req.request_id,
        "model": {"provider": "stub", "model_id": "rules-v0", "prompt_template_sha256": None},
        "response": {"final_output": output, "decision": decision, "reason_codes": []},
        "trace": {
            "retrieval": {"index_version": "credit-policy-v3.1", "documents": retrieved},
            "tool_calls": tool_calls,
        },
    }
