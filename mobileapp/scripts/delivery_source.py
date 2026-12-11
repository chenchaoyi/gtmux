"""Exact-source CI gate shared by platform delivery workflows."""
import re
from pathlib import Path
import subprocess
import sys

# These scripts run directly from mobileapp/scripts in checkout and CI jobs.
sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
import ci
from delivery_storage import open_delivery_output, prepare_delivery_directory, require_external_path


class DeliveryError(Exception):
    pass


def latest_main_push_run(commit, ci_runs):
    if not re.fullmatch(r"[0-9a-f]{40}", commit or ""):
        raise DeliveryError("Use an exact commit ID.")
    runs = [r for r in ci_runs if r.get("head_sha") == commit and r.get("head_branch") == "main" and r.get("event") == "push"]
    latest = max(runs, key=lambda r: (r.get("run_number", 0), r.get("run_attempt", 0)), default={})
    if latest.get("status") != "completed" or latest.get("conclusion") != "success":
        raise DeliveryError("Latest main CI for this exact commit must pass first.")
    return latest


def validate_ci(commit, ci_runs):
    latest_main_push_run(commit, ci_runs)


def validate_android_jobs(commit, jobs):
    """Accept the complete legacy gate or all three new gates; never a partial mix."""
    parallel = {"Android QA build and native policies", "Android phone emulator flows", "Android tablet emulator flows"}
    legacy = {"Android build and emulator flows"}
    if not isinstance(jobs, list) or not all(isinstance(job, dict) for job in jobs):
        raise DeliveryError("Android CI jobs are missing")
    relevant = [job for job in jobs if job.get("name") in parallel | legacy]
    names = {job.get("name") for job in relevant}
    required = parallel if names & parallel else legacy
    if names != required or len(relevant) != len(required) or any(
            job.get("head_sha") != commit or job.get("status") != "completed" or job.get("conclusion") != "success"
            for job in relevant):
        raise DeliveryError("Complete Android build, phone and tablet checks must pass for this exact source")


def _git_first_parent(commit):
    proc = subprocess.run(["git", "rev-parse", f"{commit}^1"], capture_output=True, text=True)
    if proc.returncode != 0:
        return None
    parent = proc.stdout.strip()
    return parent if re.fullmatch(r"[0-9a-f]{40}", parent) else None


def commit_needs_android_jobs(parent, commit):
    """Fail-closed check via scripts/ci.py whether parent..commit affects Android checks."""
    if not all(re.fullmatch(r"[0-9a-f]{40}", ref or "") for ref in (parent, commit)):
        return True
    try:
        raw = subprocess.run(
            ["git", "diff", "--name-status", "-z", "-M", "-C", parent, commit],
            check=True,
            capture_output=True,
        ).stdout
        paths = ci.parse_diff(raw) if raw else []
        if not paths:
            return False
        unit_iso = ci.confirmed_unit_test_isolation(commit)
        rel_meta = ci.confirmed_release_metadata_only(parent, commit, "push", paths)
        plan = ci.classify(paths, unit_test_isolation=unit_iso, release_metadata_only=rel_meta)
        return bool(plan["full"] or (set(plan["selected"]) & ci.ANDROID_JOBS))
    except (OSError, subprocess.CalledProcessError, ValueError):
        return True


def resolve_android_ci_source(source, fetch_runs, fetch_jobs, git_parent=None, needs_android_fn=None, max_hops=40):
    """Verify passing main CI on source and Android emulator checks on source or its verified ancestor.

    When source (or consecutive main commits above an Android-tested ancestor) is
    cryptographically proven via immutable git blobs to touch no Android-affecting
    paths (for example, confirmed release-metadata-only version stamps, docs, or
    Go/macOS-only commits), walk first-parent main history to verify the three
    Android jobs passed on the nearest tested ancestor. Fails closed on any
    unverified Android-affecting change or failed intermediate CI run.
    """
    parent_fn = git_parent or _git_first_parent
    needs_fn = needs_android_fn or commit_needs_android_jobs

    source_run = latest_main_push_run(source, fetch_runs(source))
    try:
        validate_android_jobs(source, fetch_jobs(source_run))
        return source
    except DeliveryError:
        pass

    cur = source
    for _ in range(max_hops):
        parent = parent_fn(cur)
        if not parent or not re.fullmatch(r"[0-9a-f]{40}", parent):
            break
        if needs_fn(parent, cur):
            raise DeliveryError("Complete Android build, phone and tablet checks must pass for this exact source")
        parent_run = latest_main_push_run(parent, fetch_runs(parent))
        try:
            validate_android_jobs(parent, fetch_jobs(parent_run))
            return parent
        except DeliveryError:
            cur = parent

    raise DeliveryError("Complete Android build, phone and tablet checks must pass for this exact source")
