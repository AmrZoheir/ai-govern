import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location(
    "review_policy", Path(__file__).resolve().parents[1] / ".github/workflows/review_policy.py")
policy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(policy)


class ReviewPolicyTest(unittest.TestCase):
    def setUp(self):
        self.pr = {"changed_files": 1, "head": {"sha": "current"}, "user": {"id": 1}}
        self.files = [{"filename": ".github/workflows/test.yml"}]
        self.ok = {"state": "APPROVED", "commit_id": "current",
                   "user": {"type": "User", "id": 2, "login": "reviewer"}}

    def allowed(self, *reviews, write=True):
        return policy.decision(self.pr, self.files, reviews, lambda login: write)[0]

    def test_scoped(self):
        for name in (".github/CODEOWNERS", "scripts/ci_gate_a.py", ".github/workflows/new.yml"):
            self.files = [{"filename": name}]
            self.assertFalse(self.allowed())
            self.files = [{"filename": "README.md", "previous_filename": name}]
            self.assertFalse(self.allowed())
        self.files = [{"filename": "README.md"}]
        self.assertTrue(self.allowed())

    def test_approval(self):
        self.assertTrue(self.allowed(self.ok))
        self.assertFalse(self.allowed(self.ok, write=False))
        self.assertFalse(self.allowed(dict(self.ok, commit_id="old")))
        for change in ({"id": 1}, {"type": "Bot"}):
            self.assertFalse(self.allowed(dict(self.ok, user=dict(self.ok["user"], **change))))
        for state in ("CHANGES_REQUESTED", "DISMISSED"):
            self.assertFalse(self.allowed(self.ok, dict(self.ok, state=state)))
        self.assertTrue(self.allowed(self.ok, dict(self.ok, state="COMMENTED")))

    def test_copilot_identity_and_revision(self):
        bot = {"type": "Bot", "id": 175728472, "login": "Copilot"}
        approval = dict(self.ok, user=bot)
        self.assertTrue(self.allowed(approval, write=False))
        for change in ({"id": 999}, {"type": "User"}):
            self.assertFalse(self.allowed(dict(approval, user=dict(bot, **change))))
        for state in ("COMMENTED", "PENDING", "CHANGES_REQUESTED", "DISMISSED"):
            self.assertFalse(self.allowed(dict(approval, state=state, body="APPROVED")))
        self.assertFalse(self.allowed(dict(approval, commit_id="old")))
        self.assertFalse(self.allowed(approval, dict(approval, state="DISMISSED")))
        self.pr["user"] = bot
        self.assertFalse(self.allowed(approval))

    def test_copilot_all_paths(self):
        approval = dict(self.ok, user={"type": "Bot", "id": 175728472, "login": "Copilot"})
        workflow = ".github/workflows/job.yaml"
        self.files = [{"filename": workflow, "previous_filename": ".github/workflows/a.yml"}]
        self.assertTrue(self.allowed(approval, write=False))
        for path in ("README.md", ".github/CODEOWNERS", "scripts/ci_gate_a.py",
                     ".github/workflows/review_policy.py", ".github/workflows/sub/a.yml",
                     ".github/workflows/job.yml.txt"):
            for old, new in ((workflow, path), (path, workflow)):
                self.files = [{"filename": new, "previous_filename": old}]
                self.assertFalse(self.allowed(approval))
                self.assertTrue(self.allowed(self.ok))
            self.pr["changed_files"] = 2
            self.files = [{"filename": workflow}, {"filename": path}]
            self.assertFalse(self.allowed(approval))
            self.assertTrue(self.allowed(self.ok))
            self.pr["changed_files"] = 1

    def test_status_lifecycle_offline(self):
        from unittest.mock import patch

        sha = "d54457aa3b2e20aaeff60bb8b20679753911b5f4"
        pr = dict(self.pr, head={"sha": sha}, base={"sha": "base", "ref": "main"}, state="open")
        review = dict(self.ok, commit_id=sha, user={"type": "Bot", "id": 175728472,
                                                    "login": "Copilot"})
        statuses = []

        def fake_api(path, body=None):
            if path == "/pulls/10":
                return pr
            if path == "/pulls/10/files?per_page=100&page=1":
                return [{"filename": ".github/workflows/gate-a.yml"}]
            if path == "/pulls/10/reviews?per_page=100&page=1":
                return [review]
            self.assertEqual(path, "/statuses/" + pr["head"]["sha"])
            self.assertEqual(body["context"], "Independent workflow review")
            statuses.append(body["state"])

        with patch.object(policy, "api", fake_api), patch.dict(policy.os.environ, {
                "GITHUB_REPOSITORY": "example/test", "GITHUB_RUN_ID": "123"}):
            for state, head, expected in (("COMMENTED", sha, "failure"),
                                          ("APPROVED", sha, "success"),
                                          ("APPROVED", "new-head", "failure"),
                                          ("DISMISSED", sha, "failure")):
                with self.subTest(state=state, head=head):
                    pr["head"]["sha"] = head
                    review["state"] = state
                    statuses.clear()
                    policy.check(10)
                    self.assertEqual(statuses, ["pending", expected])

    def test_incomplete(self):
        self.pr["changed_files"] = 3001
        with self.assertRaises(ValueError):
            self.allowed(self.ok)
