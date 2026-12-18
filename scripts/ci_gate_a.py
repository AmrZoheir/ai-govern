"""Run from a trusted checkout. The candidate repository is only a source of Git blobs."""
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


def stage(work, repo, sha):
    for name in ("go.mod", "go.sum", "Dockerfile", ".dockerignore", "docker-compose.yml"):
        shutil.copyfile(ROOT / name, work / name)
    for name in ("cmd", "internal", "scripts", "evaluators", EXAMPLE / "agent", EXAMPLE / "tests"):
        shutil.copytree(ROOT / name, work / name)
    for path in (APP, MANIFEST):
        (work / path).write_bytes(candidate_file(repo, sha, path))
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


def main(repo, output, *, sha=None):
    sha = sha or os.environ["GITHUB_SHA"]
    output.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        stage(work, repo, sha)
        cli = work / ("aigovern.exe" if os.name == "nt" else "aigovern")
        subprocess.run(["go", "build", "-o", cli, "./cmd/aigovern"], cwd=ROOT, check=True)
        result = work / "aigovern-out"
        result.mkdir()
        env = dict(os.environ, GITHUB_SHA=sha, AIGOVERN_RUN_ID=secrets.token_hex(24),
                   AIGOVERN_ADMIN_TOKEN=secrets.token_hex(32))

        def compose(*args, quiet=False):
            subprocess.run(["docker", "compose", "-p", "gate-" + env["AIGOVERN_RUN_ID"],
                            "-f", "docker-compose.yml", "-f", "ci.yml", *args],
                           cwd=work, env=env, check=True,
                           stdout=subprocess.DEVNULL if quiet else None,
                           stderr=subprocess.DEVNULL if quiet else None)

        keys = work / ".aigovern-keys"
        try:
            compose("build", "sandbox", "agent", "runner")
            subprocess.run([cli, "keygen", keys], check=True)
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
    sys.exit(main(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve()))
