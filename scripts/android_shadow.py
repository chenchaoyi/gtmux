#!/usr/bin/env python3
"""Run a private Android comparison. No status writes or uploads to GitHub."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from datetime import datetime
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import zipfile

from android_ci_package import identity
import android_ci_results as gate
from macos_release_source import require

REPO = "chenchaoyi/gtmux"
WORKFLOW = ".github/workflows/ci.yml"
NAMESPACE = "gtmux-android-shadow-v1"
TTL = 24 * 3600
MB = 1024 * 1024
COVERAGE = {"LANE.json": MB, "APK.json": MB, "RESULTS.json": MB}
BUILD = {"CI-PACKAGE.json": 4096, "app-qa.apk": 256 * MB}


def canonical(value):
    return json.dumps(value, sort_keys=True, allow_nan=False, separators=(",", ":")).encode()


def store(path, value):
    with path.open("xb") as file:
        file.write(canonical(value))


def digest(path, limit):
    require(not path.is_symlink() and path.is_file() and 0 < path.stat().st_size <= limit,
            "Missing or unsafe evidence file")
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


@dataclass(frozen=True)
class Target:
    source: str
    run: int
    attempt: int
    device: str
    shard: int

    def lane(self):
        return gate.lane(self.source, self.run, self.attempt, self.device, self.shard)


def api(route, output=None):
    # Fixed host and repository. Never use the inspected checkout's remote or write scopes.
    args = ["gh", "api", "--hostname", "github.com", "--method", "GET",
            f"repos/{REPO}/actions/{route}"]
    if output is None:
        return json.loads(subprocess.check_output(args, timeout=45))
    with output.open("xb") as file:
        subprocess.run(args, stdout=file, timeout=180, check=True)


def authorize(target, checkout):
    require(re.fullmatch("[0-9a-f]{40}", target.source) and target.run > 0 and target.attempt > 0
            and target.device in gate.DEVICES and target.shard in gate.PARTS, "Invalid target")
    run = api(f"runs/{target.run}")
    require(run["repository"]["full_name"] == run["head_repository"]["full_name"] == REPO
            and run["path"] == WORKFLOW and run["event"] == "push" and run["head_branch"] == "main"
            and run["id"] == target.run and run["run_attempt"] == target.attempt
            and run["head_sha"] == target.source, "Expected the specified main CI push and attempt")
    require(subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=checkout, text=True).strip()
            == target.source and not subprocess.check_output(
                ["git", "status", "--porcelain", "--untracked-files=normal"], cwd=checkout),
            "Use a clean checkout of the tested commit")
    # Compare only against the known hosted device contract. A workflow migration
    # must make the two environments explicit again.
    action = (checkout / ".github/actions/android-emulator/action.yml").read_text()
    require(re.findall(r"(?m)^ +arch: (\S+)$", action) == ["x86_64"]
            and re.findall(r"(?m)^ +api-level: (\S+)$", action) == ["36"],
            "Hosted Android environment has changed")
    return run["repository"]["id"]


def shard_job(target):
    jobs = api(f"runs/{target.run}/attempts/{target.attempt}/jobs?per_page=100")
    name = f"Android {target.device} emulator shard {target.shard}"
    matches = [job for job in jobs["jobs"] if job["name"] == name]
    require(len(jobs["jobs"]) == jobs["total_count"] and len(matches) == 1,
            "Expected one assigned hosted shard")
    job, = matches
    require(job["run_id"] == target.run and job["head_sha"] == target.source
            and job["run_attempt"] == target.attempt, "Wrong hosted shard identity")
    if job["status"] != "completed":
        require(job["status"] in ("queued", "in_progress", "waiting", "pending")
                and job["conclusion"] is None, "Unexpected hosted status")
        return None
    require(job["conclusion"] == "success", "Hosted shard did not pass")
    _, started, _ = gate.execution(job)
    require(datetime.fromisoformat(job["created_at"]) <= started,
            "A retained hosted success belongs to another attempt")
    return job["id"]


def artifact(target, repo_id, pattern):
    listing = api(f"runs/{target.run}/artifacts?per_page=100")
    require(listing["total_count"] == len(listing["artifacts"]), "Incomplete artifact list")
    rows = [a for a in listing["artifacts"] if re.fullmatch(pattern, a["name"])]
    require(len(rows) == 1 and not rows[0]["expired"], "Missing, ambiguous or expired CI artifact")
    row, = rows
    run = row["workflow_run"]
    require(run["id"] == target.run and run["head_sha"] == target.source and run["head_branch"] == "main"
            and run["repository_id"] == run["head_repository_id"] == repo_id
            and type(row["id"]) is int and row["id"] > 0, "Wrong artifact owner")
    return {key: row[key] for key in ("id", "name", "digest", "size_in_bytes")}


def unpack(row, folder, files, cache=None):
    limit = sum(files.values()) + 4096
    require(0 < row["size_in_bytes"] <= limit, "Oversized CI artifact")
    archive = folder / "artifact.zip" if cache is None else cache
    if cache is None:
        api(f'artifacts/{row["id"]}/zip', archive)
    require("sha256:" + digest(archive, limit) == row["digest"]
            and archive.stat().st_size == row["size_in_bytes"], "Wrong archive digest or size")
    with zipfile.ZipFile(archive) as z:
        require(sorted(z.namelist()) == sorted(files), "Unexpected archive members")
        for name, maximum in files.items():
            require(0 < z.getinfo(name).file_size <= maximum, "Invalid archive member size")
            with z.open(name) as src, (folder / name).open("xb") as dst:
                shutil.copyfileobj(src, dst)


def package_row(target, repo_id):
    return artifact(target, repo_id, f"android-qa-{target.run}-[1-9][0-9]*")


def package(target, row, folder):
    receipt = identity(folder, target.source, target.run, target.attempt)
    require(row["name"] == f'android-qa-{target.run}-{receipt["attempt"]}', "Build attempt mismatch")
    return receipt


def inventory(checkout):
    root = checkout / "mobileapp/e2e/android"
    cases = json.loads(subprocess.check_output(
        ["node", "-e", "console.log(JSON.stringify(require(process.argv[1]).cases))",
         str(root / "journey.cjs")], cwd=checkout, timeout=20))
    suite = gate.partition(cases)
    names = re.findall(r"""await check\(['"](\d+-[a-z0-9-]+)['"]""", (root / "run.cjs").read_text())
    require([int(n[:2]) for n in names] == list(suite[0]), "Journey names differ from case inventory")
    return suite, names


def emulator(serial, device):
    require(re.fullmatch(r"emulator-[0-9]+", serial), "Select a disposable emulator")

    def adb(*args):
        return subprocess.check_output(["adb", "-s", serial, *args], timeout=10, text=True).strip()

    name = adb("emu", "avd", "name").splitlines()[0].strip()
    require(re.fullmatch(r"gtmux-qa-[a-zA-Z0-9_-]+", name), "Expected a disposable gtmux-qa-* AVD")
    config = Path(os.environ["ANDROID_AVD_HOME"]) / f"{name}.avd/config.ini"
    actual = Path(adb("emu", "avd", "path").splitlines()[0].strip())
    require(actual.resolve() == config.parent.resolve(), "Emulator directory mismatch")
    profile = re.findall(r"(?m)^hw\.device\.name\s*=\s*(\S+)", config.read_text())
    abi = adb("shell", "getprop", "ro.product.cpu.abi")
    require(profile == [gate.DEVICES[device]] and abi in ("arm64-v8a", "x86_64")
            and adb("shell", "getprop", "ro.build.version.sdk") == "36"
            and adb("shell", "getprop", "sys.boot_completed") == "1", "Emulator profile, API or ABI mismatch")
    return {"abi": abi, "api": 36, "profile": profile[0]}


def loopback(serial):
    # Android may report boot completion before it has a route to the fixture.
    # A proxy-generated HTTP success is insufficient: the body must come from us.
    with socket.socket() as server, ThreadPoolExecutor(max_workers=1) as worker:
        server.settimeout(3)
        server.bind(("127.0.0.1", 0))
        server.listen(1)
        port = str(server.getsockname()[1])
        token = secrets.token_hex(16).encode()
        request = f"GET / HTTP/1.1\r\nHost: 10.0.2.2:{port}\r\nConnection: close\r\n\r\n".encode()
        client = worker.submit(subprocess.run,
                               ["adb", "-s", serial, "shell", "toybox", "nc", "-w", "4", "10.0.2.2", port],
                               input=request, capture_output=True, timeout=6)
        try:
            conn, _ = server.accept()
            with conn:
                conn.settimeout(2)
                if not conn.recv(1024):
                    return False
                conn.sendall(b"HTTP/1.1 200 OK\r\nContent-Length: 32\r\nConnection: close\r\n\r\n" + token)
            response = client.result()
            return response.returncode == 0 and response.stdout.partition(b"\r\n\r\n")[2] == token
        except (TimeoutError, ConnectionError, subprocess.TimeoutExpired):
            return False


def ready(serial):
    for _ in range(4):
        if loopback(serial):
            return
    raise ValueError("Emulator cannot reach 10.0.2.2. Check its network and restart the QA emulator "
                     "without inherited HTTP proxy variables.")


def coverage(folder, target, pkg, suite, names, local=False):
    gate.verify_lane(folder, suite, pkg, target.source, target.run, target.attempt, target.device, target.shard)
    result = gate.read_receipt(folder, "RESULTS.json")
    require([r["name"] for r in result["results"]] == names, "Unexpected Android case names")
    selected = [names[i-1] for i in suite[1][target.shard]]
    if not local:
        return [row["name"] for row in result["results"] if row["status"] == "passed"]
    images = {p.name: digest(p, 16 * MB) for p in sorted(folder.glob("*.png"))}
    require(all(name + ".png" in images for name in selected), "Missing case screenshot")
    return {"passed": selected, "receipts": {name: digest(folder / name, MB) for name in COVERAGE},
            "screenshots": images}


def journey(checkout, folder, apk, selection):
    env = {k: v for k, v in os.environ.items() if k in {
        "HOME", "PATH", "TMPDIR", "LANG", "JAVA_HOME", "ANDROID_HOME", "ANDROID_SDK_ROOT",
        "ANDROID_SERIAL", "ANDROID_AVD_HOME", "GTMUX_ANDROID_APPIUM_PORT", "GTMUX_ANDROID_UIAUTOMATOR_PORT"}}
    env["GTMUX_ANDROID_E2E_ONLY"] = ",".join(f"{i:02d}" for i in selection)
    with (folder / "execution.log").open("xb") as log:
        subprocess.run([sys.executable, "scripts/device_journeys.py", "android", "--app", apk,
                        "--output", folder], cwd=checkout, env=env, stdout=log, stderr=subprocess.STDOUT,
                       check=True, timeout=1800)


def verify_signature(key, message, signature):
    # The verifier supplies the public key independently. Ignore any key comment.
    parts = key.read_text().split()
    require(len(parts) >= 2 and parts[0] == "ssh-ed25519" and re.fullmatch("[a-zA-Z0-9+/=]+", parts[1]),
            "Expected a dedicated Ed25519 public key")
    with tempfile.TemporaryDirectory() as temp:
        allowed = Path(temp) / "allowed"
        allowed.write_text(f"android ssh-ed25519 {parts[1]}\n")
        subprocess.run(["ssh-keygen", "-Y", "verify", "-I", "android", "-n", NAMESPACE,
                        "-f", allowed, "-s", signature], input=message, check=True,
                       stdout=subprocess.DEVNULL, timeout=15)


def run(target, checkout, folder, ledger, private_key, cache=None):
    repo_id = authorize(target, checkout)
    shard_job(target)
    row = package_row(target, repo_id)
    folder.mkdir(mode=0o700)
    unpack(row, folder, BUILD, cache)
    pkg = package(target, row, folder)
    suite, names = inventory(checkout)
    serial = os.environ["ANDROID_SERIAL"]
    device = emulator(serial, target.device)
    ready(serial)
    evidence = folder / "evidence"
    evidence.mkdir()
    selection = suite[1][target.shard]
    task = {"namespace": NAMESPACE, "challenge": secrets.token_hex(32), "created": int(time.time()),
            "lane": target.lane(), "build": row, "package": pkg, "emulator": device,
            "selection": selection}
    ledger.mkdir(mode=0o700, exist_ok=True)
    store(ledger / task["challenge"], task)
    store(evidence / "LANE.json", task["lane"])
    journey(checkout, evidence, folder / "app-qa.apk", selection)
    require(device == emulator(serial, target.device) and package(target, row, folder) == pkg
            and gate.read_receipt(evidence, "RESULTS.json")["serial"] == serial,
            "Emulator or package changed during execution")
    result = coverage(evidence, target, pkg, suite, names, local=True)
    message = {"assignment": task, "finished": int(time.time()), "evidence": result}
    store(folder / "receipt.json", message)
    with (folder / "receipt.sig").open("xb") as signature:
        subprocess.run(["ssh-keygen", "-Y", "sign", "-f", private_key, "-n", NAMESPACE],
                       input=canonical(message), stdout=signature, check=True, timeout=60)
    return {"status": "signed", "advisory": True, "cases": len(selection), "abi": device["abi"]}


def compare(target, checkout, folder, ledger, public_key):
    message = gate.read_receipt(folder, "receipt.json")
    signature = folder / "receipt.sig"
    digest(signature, 4096)
    verify_signature(public_key, canonical(message), signature)
    task = message["assignment"]
    challenge = task["challenge"]
    require(re.fullmatch("[0-9a-f]{64}", challenge) and task["namespace"] == NAMESPACE
            and canonical(task["lane"]) == canonical(target.lane())
            and canonical(gate.read_receipt(ledger, challenge)) == canonical(task),
            "Wrong challenge or assignment")
    consumed = ledger / (challenge + ".used")
    require(not consumed.exists(), "Challenge already consumed")
    require(task["created"] <= message["finished"] <= time.time() <= task["created"] + TTL,
            "Expired or invalid execution interval")
    repo_id = authorize(target, checkout)
    row = package_row(target, repo_id)
    require(row == task["build"] and package(target, row, folder) == task["package"],
            "Build identity changed")
    suite, names = inventory(checkout)
    local = coverage(folder / "evidence", target, task["package"], suite, names, local=True)
    require(local == message["evidence"] and task["selection"] == suite[1][target.shard],
            "Local evidence differs from signed results")
    job = shard_job(target)
    if job is None:
        return {"status": "pending", "advisory": True}
    name = f"android-emulator-coverage-{target.device}-{target.shard}-{target.run}-{target.attempt}"
    remote = artifact(target, repo_id, name)
    with tempfile.TemporaryDirectory() as temp:
        unpack(remote, Path(temp), COVERAGE)
        hosted = coverage(Path(temp), target, task["package"], suite, names)
    require(hosted == local["passed"], "Different case sets")
    summary = {"status": "match", "advisory": True, **target.lane(), "job": job,
               "apk": task["package"]["sha256"], "build_attempt": task["package"]["attempt"],
               "hosted_archive": remote["digest"], "hosted_abi": "x86_64",
               "local_abi": task["emulator"]["abi"], "api": task["emulator"]["api"],
               "started": task["created"], "finished": message["finished"],
               "compared": int(time.time()), "passed": hosted, "screenshots": len(local["screenshots"])}
    # Exclusive creation is also the replay guard for concurrent verifiers.
    require(summary["compared"] <= task["created"] + TTL, "Challenge expired during comparison")
    store(consumed, summary)
    return summary


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    start = commands.add_parser("run")
    start.add_argument("--signing-key", type=Path, required=True)
    start.add_argument("--cached-zip", type=Path)
    check = commands.add_parser("compare")
    check.add_argument("--public-key", type=Path, required=True)
    for cmd in (start, check):
        cmd.add_argument("--checkout", type=Path, required=True)
        cmd.add_argument("--output", type=Path, required=True)
        cmd.add_argument("--ledger", type=Path, required=True)
        cmd.add_argument("--source", required=True)
        cmd.add_argument("--run", type=int, required=True)
        cmd.add_argument("--attempt", type=int, required=True)
        cmd.add_argument("--device", choices=gate.DEVICES, required=True)
        cmd.add_argument("--shard", type=int, choices=gate.PARTS, required=True)
    args = parser.parse_args()
    target = Target(args.source, args.run, args.attempt, args.device, args.shard)
    paths = args.checkout.resolve(), args.output.resolve(), args.ledger.resolve()
    try:
        checkout, output, ledger = paths
        require(not output.is_relative_to(checkout) and not ledger.is_relative_to(checkout)
                and not output.is_relative_to(ledger) and not ledger.is_relative_to(output),
                "Keep the private ledger, output and checkout separate")
        require(not os.getenv("GITHUB_ACTIONS"), "Run from a trusted local controller")
        if args.command == "run":
            value = run(target, *paths, args.signing_key.resolve(), args.cached_zip)
        else:
            value = compare(target, *paths, args.public_key.resolve())
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError, zipfile.BadZipFile) as exc:
        print(f"Android comparison refused: {exc}", file=sys.stderr)
        return 1
    print(json.dumps(value, sort_keys=True))
    return 2 if value["status"] == "pending" else 0


if __name__ == "__main__":
    sys.exit(main())
