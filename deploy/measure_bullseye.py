"""Read-only Android device sampling for Bullseye. Requires adb and one device.

Run two snapshots around a controlled workload. Do not reset the user's
battery history or save logs, process lists, device IDs, or screenshots.
"""
import argparse
import json
import re
import subprocess
import time

PACKAGE = "dev.woody.companion"


def read(*args):
    result = subprocess.run(["adb", "shell", *args], capture_output=True,
                            text=True, timeout=30, check=True)
    return result.stdout


def number(text, pattern, cast=int):
    match = re.search(pattern, text, flags=re.MULTILINE)
    return cast(match[1]) if match else None


def power(report, uid):
    # Only parse the target in the estimated mAh section. Android uses
    # either a numeric UID or the abbreviated user / application ID.
    if uid is None or "Estimated power use (mAh)" not in report:
        return None
    user, app = divmod(uid, 100000)
    token = f"(?:{uid}|u{user}a{app - 10000})"
    return number(report.split("Estimated power use (mAh)", 1)[1],
                  rf"^\s*Uid {token}:\s+([0-9]+(?:\.[0-9]+)?)(?:\s|$)", float)


def snapshot():
    packages = read("cmd", "package", "list", "packages", "-U", PACKAGE)
    uid = number(packages, rf"^package:{re.escape(PACKAGE)}\s+uid:(\d+)")
    if uid is None:
        raise SystemExit("Bullseye package or UID unavailable")
    graphics = read("dumpsys", "gfxinfo", PACKAGE)
    memory = read("dumpsys", "meminfo", PACKAGE)
    cpu = read("dumpsys", "cpuinfo")
    battery = read("dumpsys", "batterystats", "--charged", PACKAGE)
    return {
        "pss_kib": number(memory, r"TOTAL PSS:\s*(\d+)"),
        "rss_kib": number(memory, r"TOTAL RSS:\s*(\d+)"),
        "cpu_percent_recent": number(cpu, rf"^\s*(\d+(?:\.\d+)?)%\s+\d+/{re.escape(PACKAGE)}:", float),
        "frames": number(graphics, r"Total frames rendered:\s*(\d+)"),
        "janky": number(graphics, r"Janky frames:\s*(\d+)"),
        "estimated_mah": power(battery, uid),
        "pid": number(graphics, rf"Graphics info for pid (\d+) \[{re.escape(PACKAGE)}\]"),
    }


def changes(start, end):
    delta = {}
    for key in ("frames", "janky", "estimated_mah"):
        a, b = start[key], end[key]
        same = start["pid"] is not None and start["pid"] == end["pid"]
        valid = (key == "estimated_mah" or same) and a is not None and b is not None and b >= a
        delta[key] = round(b - a, 6) if valid else None
    return delta


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--seconds", type=int, default=300)
    parser.add_argument("--scenario", choices=("idle", "stream", "handoff", "locked"), required=True)
    args = parser.parse_args()
    if args.seconds < 1:
        parser.error("duration must be positive")
    start = snapshot()
    before = time.monotonic()
    time.sleep(args.seconds)
    end = snapshot()
    delta = changes(start, end)
    for sample in (start, end):
        del sample["pid"]
    print(json.dumps(dict(scenario=args.scenario, seconds=round(time.monotonic() - before, 2),
                          start=start, end=end, delta=delta), indent=2))


if __name__ == "__main__":
    main()
