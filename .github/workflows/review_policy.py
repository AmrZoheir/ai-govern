"""Trusted main-only check. Treat all PR fields as data, never as code."""
import json
import os
import urllib.parse
import urllib.request

CONTEXT = "Independent workflow review"


# GitHub REST /users/copilot-pull-request-reviewer%5Bbot%5D.
# Pin the account ID instead of trusting display names or review text.
COPILOT_REVIEWER_ID = 175728472


def workflow_yaml(path):
    directory, _, name = path.rpartition("/")
    return directory == ".github/workflows" and name.endswith((".yml", ".yaml"))


def protected(path):
    return path.startswith(".github/workflows/") or path in {
        ".github/CODEOWNERS", "scripts/ci_gate_a.py"
    }


def decision(pr, files, reviews, writable):
    if len(files) != pr["changed_files"] or not files:
        raise ValueError("Incomplete file list")
    if not any(protected(f["filename"]) or protected(f.get("previous_filename", ""))
               for f in files):
        return True, "No protected changes"
    # A rename must be in scope on both sides. Never delegate mixed PRs.
    workflow_only = all(workflow_yaml(f["filename"]) and
                        ("previous_filename" not in f or workflow_yaml(f["previous_filename"]))
                        for f in files)
    latest = {}
    # GitHub lists reviews in chronological order. Comments do not revoke approvals.
    for review in reviews:
        user = review["user"]
        if not user or user["id"] == pr["user"]["id"]:
            continue
        if review["state"] in ("DISMISSED", "CHANGES_REQUESTED", "APPROVED"):
            latest[user["id"]] = review
    for review in latest.values():
        if review["state"] != "APPROVED" or review["commit_id"] != pr["head"]["sha"]:
            continue
        user = review["user"]
        if user["id"] == COPILOT_REVIEWER_ID:
            if workflow_only and user["type"] == "Bot":
                return True, "GitHub Copilot approved this workflow-only revision"
            continue
        if user["type"] == "User" and writable(user["login"]):
            return True, "Independent approval verified for this revision"
    if workflow_only:
        return False, "Current revision needs approval from another writer or GitHub Copilot"
    return False, "A different user with write access must approve this revision"


def api(path, body=None):
    url = "https://api.github.com/repos/" + os.environ["GITHUB_REPOSITORY"] + path
    request = urllib.request.Request(url, headers={
        "Authorization": "Bearer " + os.environ["GH_TOKEN"],
        "Content-Type": "application/json",
    }, data=None if body is None else json.dumps(body).encode())
    with urllib.request.urlopen(request, timeout=20) as response:
        return json.load(response)


def pages(path):
    page = 1
    while True:
        rows = api(f"{path}?per_page=100&page={page}")
        yield from rows
        if len(rows) < 100:
            return
        page += 1


def writable(login):
    name = urllib.parse.quote(login, safe="")
    return api(f"/collaborators/{name}/permission")["permission"] in ("admin", "maintain", "write")


def check(number):
    path = f"/pulls/{int(number)}"
    pr = api(path)
    if pr["state"] != "open" or pr["base"]["ref"] != "main":
        return
    sha = pr["head"]["sha"]

    def status(state, message):
        print(number, state, message)
        api("/statuses/" + sha, {"state": state, "context": CONTEXT, "description": message,
            "target_url": "https://github.com/" + os.environ["GITHUB_REPOSITORY"]
                          + "/actions/runs/" + os.environ["GITHUB_RUN_ID"]})

    status("pending", "Checking changed paths and approvals")
    try:
        allowed, message = decision(pr, list(pages(path + "/files")),
                                    pages(path + "/reviews"), writable)
        current = api(path)
        if any(current[key]["sha"] != pr[key]["sha"] for key in ("head", "base")):
            raise ValueError("Revision changed during evaluation")
    except Exception:
        status("error", "Review verification incomplete")
        raise
    status("success" if allowed else "failure", message)


if __name__ == "__main__":
    with open(os.environ["GITHUB_EVENT_PATH"], encoding="utf8") as source:
        event = json.load(source)
    if "workflow_run" in event:
        # The notification is only a signal. Never load its artifacts or code.
        for item in pages("/pulls"):
            if item["head"]["sha"] == event["workflow_run"]["head_sha"]:
                check(item["number"])
    else:
        check(event["inputs"]["pr"])
