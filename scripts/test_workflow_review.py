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

    def test_incomplete(self):
        self.pr["changed_files"] = 3001
        with self.assertRaises(ValueError):
            self.allowed(self.ok)
