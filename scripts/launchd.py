"""Install or remove a per-user macOS LaunchAgent for Code Proxy."""
import argparse
import os
from pathlib import Path
import plistlib
import subprocess
import sys

LABEL = "com.fengyuzhe1201.code-proxy"


def definition(binary, home, label=LABEL):
    log = str(home / ".code-proxy" / "server.log")
    paths = [home / ".local/bin", home / "Library/pnpm", home / ".volta/bin",
             "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin",
             "/usr/sbin", "/sbin", "/usr/local/go/bin"]
    return {
        "Label": label,
        "ProgramArguments": [str(binary)],
        "WorkingDirectory": str(binary.parent),
        "EnvironmentVariables": {"HOME": str(home), "PATH": os.pathsep.join(map(str, paths))},
        "RunAtLoad": True,
        "KeepAlive": {"SuccessfulExit": False},
        "ThrottleInterval": 10,
        "Umask": 0o077,
        "StandardOutPath": log,
        "StandardErrorPath": log,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["install", "remove", "status"])
    parser.add_argument("--binary", type=Path, default=Path(__file__).resolve().parents[1] / "code-proxy")
    args = parser.parse_args()
    if sys.platform != "darwin" or os.getuid() == 0:
        parser.error("Run as the signed-in macOS user without sudo.")
    home = Path.home()
    plist = home / "Library/LaunchAgents" / (LABEL + ".plist")
    domain = f"gui/{os.getuid()}"
    target = domain + "/" + LABEL
    if args.action == "status":
        return subprocess.call(["launchctl", "print", target])
    if args.action == "remove":
        if not plist.exists():
            return 0
        if subprocess.call(["launchctl", "print", target], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL) == 0:
            subprocess.run(["launchctl", "bootout", target], check=True)
        plist.unlink()
        return 0
    binary = args.binary.resolve()
    if not binary.is_file() or not os.access(binary, os.X_OK):
        parser.error("Build Code Proxy first or supply --binary.")
    if plist.exists():
        parser.error("Agent already installed. Use status or remove first.")
    plist.parent.mkdir(parents=True, exist_ok=True)
    (home / ".code-proxy").mkdir(mode=0o700, exist_ok=True)
    with plist.open("xb") as f:
        plistlib.dump(definition(binary, home), f)
    try:
        subprocess.run(["launchctl", "bootstrap", domain, str(plist)], check=True)
    except subprocess.CalledProcessError:
        plist.unlink()
        raise
    print(plist)
    return 0


if __name__ == "__main__":
    sys.exit(main())
