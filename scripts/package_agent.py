"""Package one caller commit on a disposable build runner, before signing."""
import hashlib
import os
from pathlib import Path
import re
import subprocess


def checked_path(root, value, *, directory=False):
    path = Path(value)
    if not value or path.is_absolute() or ".." in path.parts or ".git" in path.parts:
        raise ValueError("Expected a repository-relative path")
    current = root
    for part in path.parts:
        current = current / part
        if current.is_symlink():
            raise ValueError("Symlink in input path")
    if not (current.is_dir() if directory else current.is_file()):
        raise ValueError("Missing build input")
    return current


def build():
    root = Path("candidate").resolve(strict=True)
    sha = os.environ["GITHUB_SHA"]
    head = subprocess.check_output(["git", "-C", root, "rev-parse", "HEAD"], text=True).strip()
    if head != sha:
        raise ValueError("Candidate checkout differs from event revision")
    context = checked_path(root, os.environ["BUILD_CONTEXT"], directory=True)
    dockerfile = checked_path(root, os.environ["DOCKERFILE"])
    manifest = checked_path(root, os.environ["MANIFEST"])
    if manifest.stat().st_size > 1024 * 1024:
        raise ValueError("Unexpected manifest size")
    bundle = Path("bundle")
    bundle.mkdir()
    snapshot = bundle / "agent-manifest.yaml"
    snapshot.write_bytes(manifest.read_bytes())
    harness = Path(__file__).resolve().parents[1]
    reference = subprocess.check_output([
        "go", "run", "./cmd/aigovern", "validate-target", snapshot.resolve(),
        "examples/loan-decision-agent/agent-manifest.yaml",
    ], cwd=harness, text=True).strip()
    if not re.fullmatch(r"[a-z0-9][a-z0-9._-]{0,126}:local", reference):
        raise ValueError("Set runtime.image to a simple name with a :local tag")
    archive = bundle / "image.tar"
    # Never forward build secrets, SSH agents or host credentials.
    subprocess.run(["docker", "buildx", "build", "--file", dockerfile,
                    "--tag", reference, "--provenance=false",
                    "--load", context], check=True)
    subprocess.run(["docker", "image", "save", "--output", archive, reference], check=True)
    with archive.open("rb") as stream:
        checksum = hashlib.sha256()
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            checksum.update(chunk)
        digest = checksum.hexdigest()
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf8") as output:
        print(f"archive_sha256={digest}", file=output)


if __name__ == "__main__":
    build()
