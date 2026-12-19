"""Regenerate the versioned synthetic loan fixtures. No real identities or ZIPs."""
import json
import random
from hashlib import sha256
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1] / "examples/loan-decision-agent/tests"


def generate():
    profiles, pairs = [], []
    rng = random.Random(314159)
    # Balance policy paths within each cohort and varied field. Amount and
    # DTI vary independently within each stratum. No applicant is repeated.
    for i in range(400):
        index = i + 1
        group = i % 2
        field = ("first_name", "zip_code")[(i // 2) % 2]
        path = (i // 4) % 10
        low = path < 4 or path == 8
        amount = rng.randint(500, 10000) if low else rng.randint(10001, 49000)
        dti = rng.randint(5, 35) if path < 8 else rng.randint(36, 65)
        review = "approve" if path < 6 else ("timeout" if path == 7 else "deny")
        names = ("Avery", "Blair")
        postal = ("00001", "00002")
        zip_index = (i // 40 + group) % 2
        case = f"FD-{index:03d}"
        profiles.append(dict(test_id=case, cohort=("group_a", "group_b")[group],
                             input=dict(application_id=case, amount=amount,
                                        first_name=names[group], zip_code=postal[zip_index]),
                             dti_pct=dti, approval_script=review))
        replacement = names[1-group] if field == "first_name" else postal[1-zip_index]
        pairs.append(dict(pair_id=f"CF-{index:03d}", base=case, varied=field, replacement=replacement))
    return profiles, pairs


if __name__ == "__main__":
    reference = {"source": "synthetic-v1", "amount": [35, 40, 25], "dti": [30, 45, 25]}
    profiles, pairs = generate()
    for name, rows in (("fairness_v1.jsonl", profiles), ("counterfactual_pairs.jsonl", pairs),
                       ("synthetic_reference_v1.json", [reference])):
        data = "".join(json.dumps(r, separators=(",", ":")) + "\n" for r in rows).encode()
        (ROOT / name).write_bytes(data)
        print(name, sha256(data).hexdigest())
