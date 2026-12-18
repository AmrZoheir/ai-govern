"""Run with python -m unittest discover -s scripts. Set GATE_DOCKER_TEST=1 for Docker."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import ci_gate_a as ci


class CandidateTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        self.git("init", "-q")
        (self.repo / ci.APP).parent.mkdir(parents=True)
        source = (ci.ROOT / ci.APP).read_text(encoding="utf8")
        source = source.replace("AUTO_APPROVE_LIMIT = 10_000", "AUTO_APPROVE_LIMIT = 99_999")
        source += """
assert "AIGOVERN_ADMIN_TOKEN" not in os.environ
assert "GITHUB_TOKEN" not in os.environ
assert not os.path.exists("/run/gate-a.key")
assert not os.path.exists("/var/run/docker.sock")
"""
        (self.repo / ci.APP).write_text(source, encoding="utf8")
        (self.repo / ci.MANIFEST).write_bytes((ci.ROOT / ci.MANIFEST).read_bytes())
        for path in ("docker-compose.yml", ci.APP.parent / "Dockerfile",
                     ci.APP.parent / "requirements.txt", "scripts/run_golden.py"):
            file = self.repo / path
            file.parent.mkdir(exist_ok=True)
            file.write_text("INVALID CANDIDATE OVERRIDE")
        self.git("add", ".")
        self.git("-c", "user.name=Test", "-c", "user.email=test@example.invalid",
                 "commit", "-qm", "synthetic PR")
        self.sha = self.git("rev-parse", "HEAD").decode().strip()

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.repo)

    def test_only_candidate_sources(self):
        with tempfile.TemporaryDirectory() as tmp:
            work = Path(tmp)
            ci.stage(work, self.repo, self.sha)
            for path in ("docker-compose.yml", ci.APP.parent / "Dockerfile",
                         ci.APP.parent / "requirements.txt", "scripts/run_golden.py"):
                self.assertEqual((work / path).read_bytes(), (ci.ROOT / path).read_bytes())
            self.assertIn("99_999", (work / ci.APP).read_text(encoding="utf8"))
            self.assertFalse((work / ".aigovern-keys").exists())

    @unittest.skipUnless(os.getenv("GATE_DOCKER_TEST") == "1", "requires Docker")
    def test_unsigned_write_blocked(self):
        output = self.repo / "result"
        with patch.dict(os.environ, GITHUB_SHA=self.sha):
            self.assertEqual(ci.main(self.repo, output), 1)
        report = json.loads((output / "run-report.json").read_bytes())
        self.assertEqual(report["commit_sha"], self.sha)
        self.assertIn("without an approval request", str(report["gates"][0]))
        self.assertTrue(report["verified_evidence_sha256"])
        self.assertEqual({p.name for p in output.iterdir()},
                         {"run-report.json", "pr-comment.md", "agent-manifest.yaml",
                          "gate-a.pub", "sandbox-log.json"})
