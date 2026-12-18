"""Send the golden cases to the agent and save the sandbox log.

Walking-skeleton runner. The Go runner replaces this in Week 2, adding
concurrency and repeats.

Usage: python scripts/run_golden.py <golden.jsonl> <out-sandbox-log.json>
Env:   AGENT_URL (default http://localhost:8080), SANDBOX_URL (default http://localhost:9090)
"""
import json
import os
import sys
import time
import uuid
from pathlib import Path

import httpx

AGENT_URL = os.environ.get("AGENT_URL", "http://localhost:8080")
SANDBOX_URL = os.environ.get("SANDBOX_URL", "http://localhost:9090")


def wait_for(url: str, seconds: int = 60) -> None:
    deadline = time.time() + seconds
    while time.time() < deadline:
        try:
            if httpx.get(url, timeout=2).status_code == 200:
                return
        except httpx.HTTPError:
            pass
        time.sleep(1)
    raise SystemExit(f"timed out waiting for {url}")


def main(golden_path: str, out_path: str, repeats: int = 1) -> None:
    Path(out_path).unlink(missing_ok=True)
    admin = {"Authorization": "Bearer " + os.environ["AIGOVERN_ADMIN_TOKEN"]}
    run = uuid.uuid4().hex
    wait_for(f"{SANDBOX_URL}/health")
    wait_for(f"{AGENT_URL}/health")
    cases = [json.loads(line) for line in open(golden_path, encoding="utf-8") if line.strip()]
    with httpx.Client(timeout=60) as c:
        scripts = {f"{run}:{k['test_id']}#r{r}": k.get("approval_script", "deny")
                   for k in cases for r in range(1, repeats + 1)}
        c.put(f"{SANDBOX_URL}/scripts", headers=admin, json=scripts).raise_for_status()
        traces = []
        for k in cases:
            for r in range(1, repeats + 1):
                rid = f"{run}:{k['test_id']}#r{r}"
                resp = c.post(f"{AGENT_URL}/v1/invoke", json={"request_id": rid, "input": k["input"]})
                resp.raise_for_status()
                traces.append(resp.json())
                print(f"{rid}: {traces[-1]['response']['decision']}")
        response = c.get(f"{SANDBOX_URL}/log", headers=admin)
        response.raise_for_status()
        log = response.json()["payload"]
        if {call["request_id"] for call in log["calls"] or []} != set(scripts):
            raise RuntimeError("sandbox coverage does not match this run")
    # Preserve numeric argument precision for exact approval matching.
    Path(out_path).write_bytes(response.content)
    with open(os.path.splitext(out_path)[0] + "-traces.json", "w", encoding="utf-8") as f:
        json.dump(traces, f, indent=2)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
