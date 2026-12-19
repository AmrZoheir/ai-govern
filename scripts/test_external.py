"""The target supplies only a manifest. All scenarios come from the trusted suite."""
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import ci_gate_a as ci


class ExternalTest(unittest.TestCase):
    def test_external_target_is_data_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            work = root / "staged"
            work.mkdir()
            manifest = root / "any-name.yaml"
            manifest.write_bytes((ci.ROOT / ci.MANIFEST).read_bytes())
            (root / "docker-compose.yml").write_text("not a trusted definition")
            (root / "tests").mkdir()
            (root / "tests/golden_eval.jsonl").write_text("candidate scenarios")
            with patch.object(ci, "candidate_file", side_effect=AssertionError):
                ci.stage(work, None, None, manifest=manifest)
            self.assertFalse((work / ci.APP.parent).exists())
            for path in (Path("docker-compose.yml"), ci.EXAMPLE / "tests/golden_eval.jsonl"):
                self.assertEqual((work / path).read_bytes(), (ci.ROOT / path).read_bytes())
            image = "sha256:" + "a" * 64
            with patch("subprocess.check_output", side_effect=["other:v1", image]):
                self.assertEqual(ci.external_image(work, "cli"), image)
            config = (work / "ci.yml").read_text()
            self.assertIn(image, config)
            self.assertNotIn("other:v1", config)
            self.assertIn("pull_policy: never", config)
            with patch("subprocess.check_output", side_effect=["other:v1", "invalid"]):
                with self.assertRaises(ValueError):
                    ci.external_image(work, "cli")
