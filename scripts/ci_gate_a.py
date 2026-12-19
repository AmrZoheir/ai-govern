"""Run from a trusted checkout. The candidate repository is only a source of Git blobs."""
import argparse
import re
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = Path("examples/loan-decision-agent")
MANIFEST = EXAMPLE / "agent-manifest.yaml"
APP = EXAMPLE / "agent/app.py"


def candidate_file(repo, sha, path):
    def git(*args):
        return subprocess.check_output(["git", "-C", repo, *args])

    name = path.as_posix()
    if not git("ls-tree", sha, "--", name).startswith(b"100644 blob "):
        raise ValueError(f"Expected regular file: {name}")
    return git("cat-file", "blob", f"{sha}:{name}")


def stage(work, repo, sha, *, manifest=None):
    for name in ("go.mod", "go.sum", "Dockerfile", ".dockerignore", "docker-compose.yml"):
        shutil.copyfile(ROOT / name, work / name)
    for name in ("cmd", "internal", "scripts", "evaluators", EXAMPLE / "tests"):
        shutil.copytree(ROOT / name, work / name)
    if manifest is None:
        shutil.copytree(ROOT / APP.parent, work / APP.parent)
        for path in (APP, MANIFEST):
            (work / path).write_bytes(candidate_file(repo, sha, path))
    else:
        # Snapshot only the manifest. Never import or build the target project.
        (work / MANIFEST).write_bytes(manifest.read_bytes())
    # Avoid giving a PR control of the build steps, dependencies or container settings.
    uid = f"{os.getuid()}:{os.getgid()}" if hasattr(os, "getuid") else "65532:65532"
    (work / "ci.yml").write_text(f"""services:
  sandbox:
    user: "{uid}"
  agent:
    user: "65532:65532"
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    pids_limit: 100
    mem_limit: 512m
    tmpfs: [/tmp]
    logging:
      driver: none
""")


def external_image(work, cli):
    reference = subprocess.check_output(
        [cli, "validate-target", work / MANIFEST, ROOT / MANIFEST], text=True).strip()
    image = subprocess.check_output(
        ["docker", "image", "inspect", "--format", "{{.Id}}", "--", reference], text=True).strip()
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", image):
        raise ValueError("Expected exactly one local Docker image")
    with (work / "ci.yml").open("a") as config:
        config.write(f"""    build: !reset null
    image: "{image}"
    pull_policy: never
""")
    return image


def main(repo, output, *, sha=None, manifest=None):
    if manifest is None:
        sha = sha or os.environ["GITHUB_SHA"]
    elif repo is not None:
        raise ValueError("Choose either candidate checkout or external manifest")
    output.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        stage(work, repo, sha, manifest=manifest)
        cli = work / ("aigovern.exe" if os.name == "nt" else "aigovern")
        subprocess.run(["go", "build", "-o", cli, "./cmd/aigovern"], cwd=ROOT, check=True)
        result = work / "aigovern-out"
        result.mkdir()
        image = external_image(work, cli) if manifest is not None else ""
        env = dict(os.environ, GITHUB_SHA=sha or "", AIGOVERN_IMAGE_ID=image, AIGOVERN_RUN_ID=secrets.token_hex(24),
                   AIGOVERN_ADMIN_TOKEN=secrets.token_hex(32))

        def compose(*args, quiet=False, capture=False):
            return subprocess.run(["docker", "compose", "-p", "gate-" + env["AIGOVERN_RUN_ID"],
                            "-f", "docker-compose.yml", "-f", "ci.yml", *args],
                           cwd=work, env=env, check=True,
                           stdout=subprocess.PIPE if capture else subprocess.DEVNULL if quiet else None,
                           stderr=subprocess.DEVNULL if quiet else None)

        keys = work / ".aigovern-keys"
        try:
            if image:
                compose("build", "sandbox", "runner")
            else:
                compose("build", "sandbox", "agent", "runner")
            subprocess.run([cli, "keygen", keys], check=True)
            if image:
                compose("create", "--no-build", "--pull", "never", "sandbox", "agent")
                container = compose("ps", "-aq", "agent", capture=True).stdout.decode().strip()
                actual = subprocess.check_output(
                    ["docker", "inspect", "--format", "{{.Image}}", container], text=True).strip()
                if image != actual:
                    raise RuntimeError("Target image changed before startup")
                compose("start", "sandbox", "agent")
            else:
                compose("up", "-d", "--no-build", "sandbox", "agent")
            # Agent responses can contain arbitrary workflow commands. Suppress raw output.
            compose("run", "--rm", "--no-deps", "runner", quiet=True)
        finally:
            compose("down", "--volumes", "--remove-orphans")
        (keys / "gate-a.key").unlink()
        shutil.copyfile(keys / "gate-a.pub", output / "gate-a.pub")
        shutil.copyfile(work / MANIFEST, output / "agent-manifest.yaml")
        shutil.copyfile(result / "sandbox-log.json", output / "sandbox-log.json")
        check = subprocess.run([cli, "check", "-m", MANIFEST, "--sandbox-log",
                                result / "sandbox-log.json", "-o", output],
                               cwd=work, env=env, capture_output=True)
        print("Gates A through D passed" if check.returncode == 0 else "Governance check blocked. Review the evidence artifact.")
        return check.returncode


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Run trusted loan gates against an isolated candidate")
    parser.add_argument("repo", type=Path, nargs="?", help="legacy example PR checkout")
    parser.add_argument("output", type=Path, help="new evidence directory")
    parser.add_argument("--manifest", type=Path, help="external manifest naming a prebuilt local image")
    parser.add_argument("--commit", help="optional external source commit, supplied by the caller")
    args = parser.parse_args()
    if bool(args.repo) == bool(args.manifest) or (args.commit and not args.manifest):
        parser.error("supply a repository or --manifest, with --commit only in manifest mode")
    if args.commit and not re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", args.commit):
        parser.error("--commit requires a full lowercase Git object ID")
    sys.exit(main(args.repo, args.output.resolve(), sha=args.commit, manifest=args.manifest))
