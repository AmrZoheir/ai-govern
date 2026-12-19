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

    def test_wrong_checkout_aborts(self):
        with patch.dict(os.environ, GITHUB_SHA="expected"), patch.object(
                Path, "resolve", return_value=Path("candidate")), patch(
                "subprocess.check_output", return_value="other"):
            with self.assertRaisesRegex(ValueError, "revision"):
                build()
