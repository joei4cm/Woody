"""Publish only archives built by both successful main workflows for the tag."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile


def gh(*args):
    return subprocess.check_output(["gh", *map(str, args)], text=True).strip()


def api(route):
    return json.loads(gh("api", "repos/{owner}/{repo}/" + route))


def download_main(workflow, sha, destination):
    runs = api(f"actions/workflows/{workflow}/runs?branch=main&event=push&head_sha={sha}")
    run = runs["workflow_runs"][0]
    if (run["head_sha"], run["head_branch"], run["event"], run["conclusion"]) != (sha, "main", "push", "success"):
        raise ValueError(f"{workflow} must pass on main first")
    jobs = api(f"actions/runs/{run['id']}/jobs?per_page=100")["jobs"]
    if not jobs or any(job["conclusion"] != "success" for job in jobs):
        raise ValueError("Not all checks passed")
    gh("run", "download", run["id"], "-D", destination)


def sha256(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def collect(build, out):
    expected = {
        "Woody-linux-amd64": [".deb", ".rpm", ".tar.gz", ".tar.gz"],
        "Bullseye-linux-amd64": [".deb", ".rpm", ".tar.gz"],
        "Woody-windows-amd64": [".exe"] * 2,
        "Bullseye-windows-amd64": [".exe"],
        "Woody-darwin-universal": [".dmg", ".tar.gz"],
        "Bullseye-darwin-universal": [".dmg"],
        "Bullseye-android-arm64": [".apk", ".aab"],
        "Bullseye-ios-simulator": ["-simulator.zip", "-unsigned.xcarchive.zip"],
    }
    for brand in ("Woody-", "Bullseye-"):
        for target in ("linux", "windows"):
            expected[brand + target + "-arm64"] = expected[brand + target + "-amd64"]
    for group, endings in expected.items():
        folder = build / group
        brand, target = group.split("-", 1)
        remaining = endings.copy()
        for entry in (folder / "SHA256SUMS").read_text().splitlines():
            digest, name = entry.split(maxsplit=1)
            name = name.removeprefix("*")
            prefix = ("woody-ui", "woody-headless") if brand == "Woody" else "bullseye"
            if not name.startswith(prefix) or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.+-]+", name):
                raise ValueError("Unexpected package name")
            remaining.remove(next(e for e in remaining if name.endswith(e)))
            src = folder / name
            if src.is_symlink() or not src.stat().st_size or sha256(src) != digest:
                raise ValueError(f"Checksum mismatch for {name}")
            if name == "woody-headless.exe":
                name = "woody-headless-" + target + ".exe"
            if (out / name).exists():
                raise ValueError(f"Duplicate package {name}")
            src.rename(out / name)
        if remaining:
            raise ValueError(f"Incomplete {target} archives")
    sums = {p.name: sha256(p) for p in sorted(out.iterdir())}
    manifest = out / "SHA256SUMS"
    manifest.write_text("".join(f"{digest}  {name}\n" for name, digest in sums.items()))
    sums[manifest.name] = sha256(manifest)
    return sums


def publish():
    tag, sha = os.environ["GITHUB_REF_NAME"], os.environ["GITHUB_SHA"]
    if tag != "v0.0.1_" + sha[:6] or api("commits/main")["sha"] != sha:
        raise ValueError("Tag must identify the verified main tip")
    with tempfile.TemporaryDirectory() as tmp:
        build = Path(tmp) / "in"
        out = Path(tmp) / "out"
        out.mkdir()
        for workflow in ("ci.yml", "companion.yml"):
            download_main(workflow, sha, build)
        digests = collect(build, out)
        gh("release", "create", tag, "--draft", "--prerelease", "--verify-tag",
           "--title", "Woody & Bullseye " + tag, "--notes-file", "docs/release.md",
           *sorted(out.iterdir()))
        draft = next(r for r in api("releases?per_page=100") if r["tag_name"] == tag and r["draft"])
        assets = api(f"releases/{draft['id']}/assets?per_page=100")
        if {a["name"]: a["digest"] for a in assets} != {k: "sha256:" + v for k, v in digests.items()}:
            raise ValueError("Uploaded asset verification failed. Inspect the draft.")
        print(gh("release", "edit", tag, "--draft=false", "--prerelease"))


if __name__ == "__main__":
    publish()
