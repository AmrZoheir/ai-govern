import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from package_agent import build, checked_path


class PackageTest(unittest.TestCase):
    def test_paths_stay_in_caller(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "agent").mkdir()
            file = root / "agent/Dockerfile"
            file.touch()
            self.assertEqual(checked_path(root, ".", directory=True), root)
            self.assertEqual(checked_path(root, "agent/Dockerfile"), file)
            for value in ("", str(file), "../Dockerfile", ".git/config", "agent", "missing"):
                with self.assertRaises(ValueError):
                    checked_path(root, value)
            if os.name != "nt":
                (root / "link").symlink_to(file)
                with self.assertRaises(ValueError):
                    checked_path(root, "link")

    def test_export_uses_local_driver_and_hashes_archive(self):
        import hashlib
        with tempfile.TemporaryDirectory() as tmp:
            previous = Path.cwd()
            os.chdir(tmp)
            try:
                root = Path("candidate")
                root.mkdir()
                (root / "Dockerfile").touch()
                (root / "agent.yaml").write_text("profile")
                def docker(args, check):
                    if args[1:3] == ["image", "save"]:
                        Path(args[4]).write_bytes(b"test archive")
                with patch.dict(os.environ, GITHUB_SHA="sha", BUILD_CONTEXT=".",
                                DOCKERFILE="Dockerfile", MANIFEST="agent.yaml",
                                GITHUB_OUTPUT="job-output"), patch(
                        "subprocess.check_output", side_effect=["sha", "sample:local"]), patch(
                        "subprocess.run", side_effect=docker) as run:
                    build()
                self.assertIn("--load", run.call_args_list[0].args[0])
                self.assertEqual(run.call_args_list[1].args[0][-1], "sample:local")
                digest = hashlib.sha256(b"test archive").hexdigest()
                self.assertEqual(Path("job-output").read_text().strip(), "archive_sha256=" + digest)
                self.assertEqual(Path("bundle/agent-manifest.yaml").read_text(), "profile")
            finally:
                os.chdir(previous)

    def test_wrong_checkout_aborts(self):
        with patch.dict(os.environ, GITHUB_SHA="expected"), patch.object(
                Path, "resolve", return_value=Path("candidate")), patch(
                "subprocess.check_output", return_value="other"):
            with self.assertRaisesRegex(ValueError, "revision"):
                build()
