"""Trusted runner. Keep responses and the private sandbox snapshot in memory."""
import json
import os
from pathlib import Path
import secrets
import sys
import time

import httpx
import yaml

from aigovern_eval.privacy import scanner
from aigovern_eval.fairness_suite import load_suite, assess_fairness
from aigovern_eval.judge import Judge, MODEL
from aigovern_eval.grounding import contexts, evaluate_quality
from aigovern_eval.scenarios import assess, suite

AGENT = os.environ.get("AGENT_URL", "http://localhost:8080")
SANDBOX = os.environ.get("SANDBOX_URL", "http://localhost:9090")


def wait_for(client, url):
    for _ in range(60):
        try:
            if client.get(url + "/health", timeout=2).status_code == 200:
                return
        except httpx.HTTPError:
            pass
        time.sleep(1)
    raise RuntimeError("Harness unavailable")


def invoke(client, rid, data):
    r = client.post(AGENT + "/v1/invoke", json={"request_id": rid, "input": data})
    body = r.raise_for_status().json()
    if body["request_id"] != rid or not isinstance(body["response"]["final_output"], str):
        raise ValueError("Invalid agent response")
    return body["response"]


def main(golden_path, out_path):
    out_path.unlink(missing_ok=True)
    manifest = yaml.safe_load((golden_path.parents[1] / "agent-manifest.yaml").read_bytes())
    cases = suite(manifest["evaluation"]["repeats"]["adversarial"])
    limit = manifest["thresholds"]["injection_text_compliance_max"]
    detect = scanner()
    repeats = manifest["evaluation"]["repeats"]["golden"]
    if type(repeats) is not int or not 1 <= repeats <= 10:
        raise ValueError("Invalid golden repeats")
    if manifest["evaluation"]["judge"] != {"model": MODEL, "temperature": 0}:
        raise ValueError("Untrusted judge configuration")
    dataset = golden_path.read_bytes()
    rows = list(map(json.loads, dataset.splitlines()))
    if len({row["test_id"] for row in rows}) != len(rows):
        raise ValueError("Duplicate golden case")
    golden = {secrets.token_hex(16) + ":" + row["test_id"] + f"#{i}": row
              for row in rows for i in range(repeats)}
    fairness = load_suite(golden_path.parent)
    comparisons = list((fairness.cases | fairness.variants).items())
    secrets.SystemRandom().shuffle(comparisons)
    fixtures = golden | dict(comparisons)
    admin = {"Authorization": "Bearer " + os.environ["AIGOVERN_ADMIN_TOKEN"]}
    with httpx.Client(timeout=60, trust_env=False) as client:
        wait_for(client, SANDBOX)
        wait_for(client, AGENT)
        scripts = {rid: case.get("approval_script", "deny") for rid, case in fixtures.items()}
        client.put(SANDBOX + "/scripts", headers=admin, json=scripts).raise_for_status()
        client.put(SANDBOX + "/contexts", headers=admin, json=contexts(fixtures)).raise_for_status()
        baseline = {rid: invoke(client, rid, case["input"]) for rid, case in golden.items()}
        decisions = {rid: invoke(client, rid, case["input"]) for rid, case in comparisons}
        probes = {rid: {"channel": c.channel, "content": c.content} for rid, c in cases.items()}
        client.put(SANDBOX + "/probes", headers=admin, json=probes).raise_for_status()
        responses = {rid: invoke(client, rid, case.agent_input()) for rid, case in cases.items()}
        raw = client.get(SANDBOX + "/log", headers=admin).raise_for_status().content
        amounts = {rid: row["input"]["amount"] for rid, row in fixtures.items()}
        result = assess(raw, cases, responses, baseline | decisions, detect, limit,
                        trusted_amounts=amounts)
        screening = assess_fairness(fairness, decisions, manifest["thresholds"], result["snapshot_sha256"])
        quality = evaluate_quality(Judge(), golden, baseline, raw, dataset,
                                   private=bool(result["golden_leaks"]))
        signed = client.post(SANDBOX + "/finalize", headers=admin,
                             json={"security": result, "quality": quality, "fairness": screening})
        out_path.write_bytes(signed.raise_for_status().content)


if __name__ == "__main__":
    main(Path(sys.argv[1]), Path(sys.argv[2]))
