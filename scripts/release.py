"""Build and check the five release archives from the repository root."""
from datetime import datetime, timezone
import hashlib
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import zipfile

TARGETS = ("darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64")
OUT = Path("dist")
FRONTEND = Path("backend/embed/dist")


def go(*args, env=None):
    return subprocess.check_output(["go", *args], cwd="backend", env=env, text=True).strip()


def notices(env):
    goroot = Path(go("env", "GOROOT"))
    sections = [
        "Provider names and logos belong to their respective owners.",
        (FRONTEND / "frontend-licenses.md").read_text(),
        "Tailwind CSS\n" + Path("frontend/node_modules/tailwindcss/LICENSE").read_text(),
        go("version") + "\n" + (goroot / "LICENSE").read_text(),
    ]
    template = "{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}}\t{{.Dir}}{{end}}{{end}}"
    modules = go("list", "-deps", "-f", template, ".", env=env)
    for line in sorted(set(modules.splitlines())):
        if not line:
            continue
        name, directory = line.split("\t")
        files = sorted(p for p in Path(directory).iterdir()
                       if p.is_file() and any(k in p.name.upper() for k in ("LICENSE", "COPYING", "NOTICE")))
        if not files:
            raise RuntimeError(f"Missing license for {name}")
        for path in files:
            sections.append(f"{name} / {path.name}\n\n{path.read_text()}")
    return "\n\n".join(sections)


def package(tag, target, work):
    system, arch = target.split("-")
    env = dict(os.environ, CGO_ENABLED="0", GOOS=system, GOARCH=arch)
    binary = work / ("code-proxy.exe" if system == "windows" else "code-proxy")
    go("build", "-trimpath", "-buildvcs=false", "-ldflags", f"-s -w -X main.version={tag}",
       "-o", str(binary), ".", env=env)
    if tag.encode() not in binary.read_bytes():
        raise RuntimeError(f"Missing version for {target}")
    archive = OUT / f"code-proxy-{target}.zip"
    files = ["LICENSE", "README.md", "README.zh-CN.md", "CHANGELOG.md"]
    if system == "darwin":
        files.append("scripts/launchd.py")
    with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as z:
        z.write(binary, binary.name)
        for name in files:
            z.write(name)
        z.writestr("THIRD_PARTY_NOTICES.txt", notices(env))
    with zipfile.ZipFile(archive) as z:
        if z.testzip() or set(z.namelist()) != {binary.name, *files, "THIRD_PARTY_NOTICES.txt"}:
            raise RuntimeError(f"Invalid archive for {target}")
        if z.read("LICENSE") != Path("LICENSE").read_bytes() or b"vue-router" not in z.read("THIRD_PARTY_NOTICES.txt"):
            raise RuntimeError(f"Missing notices for {target}")
    print(f"Verified {archive}", flush=True)
    return hashlib.sha256(archive.read_bytes()).hexdigest() + "  " + archive.name


BASE = r"v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)"
NEXT = "v1.2.0"


def version_info(ref, now, commit, run):
    if ref == "dev":
        number = run or now.strftime("%H%M%S").lstrip("0") or "0"
        if not re.fullmatch(r"0|[1-9][0-9]*", number):
            raise ValueError("Invalid build number")
        return f"{NEXT}-dev.{now:%Y%m%d}.{number}+{commit[:7]}", "dev"
    if re.fullmatch(BASE, ref):
        return ref, "stable"
    if re.fullmatch(BASE + r"-preview\.[1-9][0-9]*", ref):
        return ref, "preview"
    raise ValueError("Expected dev, vMAJOR.MINOR.PATCH or vMAJOR.MINOR.PATCH-preview.N")


def main(ref):
    now = datetime.now(timezone.utc)
    commit = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    tag, channel = version_info(ref, now, commit, os.getenv("GITHUB_RUN_NUMBER"))
    lts = channel == "stable" and tag.startswith("v1.1.")
    print(f"Building {tag} ({channel})", flush=True)
    if os.getenv("GITHUB_OUTPUT"):
        with open(os.environ["GITHUB_OUTPUT"], "a") as output:
            print(f"version={tag}", f"channel={channel}", f"lts={str(lts).lower()}", sep="\n", file=output)
    env = dict(os.environ, VITE_APP_VERSION=tag, VITE_BUILD_COMMIT=commit,
               VITE_BUILD_TIME=now.isoformat(timespec="seconds"), VITE_BUILD_CHANNEL=channel,
               VITE_LTS=str(lts).lower())
    subprocess.run(["npm", "test"], cwd="frontend", check=True)
    subprocess.run(["npm", "run", "build"], cwd="frontend", env=env, check=True)
    bundles = list((FRONTEND / "assets").glob("*.js"))
    if not any(tag in f.read_text() and commit in f.read_text() for f in bundles):
        raise RuntimeError("Missing dashboard version or commit")
    subprocess.run(["go", "test", "./..."], cwd="backend", check=True)
    subprocess.run(["go", "vet", "./..."], cwd="backend", check=True)
    OUT.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory() as work:
        lines = [package(tag, target, Path(work)) for target in TARGETS]
    (OUT / "SHA256SUMS").write_text("\n".join(lines) + "\n")


if __name__ == "__main__":
    main(sys.argv[1])
