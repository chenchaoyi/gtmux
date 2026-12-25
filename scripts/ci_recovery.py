"""Request bounded retries for unallocated hosted Apple CI jobs, using metadata only."""
import json
import os
from pathlib import Path
import subprocess
from urllib.parse import urlencode


CAPACITY = "The job was not acquired by Runner of type hosted even after multiple attempts"
APPLE = {
    "iOS app and extensions compile (unsigned)": {"macos-15", "macos-15-intel"},
    "menu-bar app build (macOS)": {"macos-26"},
}


def api(path, method="GET"):
    response = subprocess.check_output(
        ["gh", "api", "--method", method, f"repos/{os.environ['GITHUB_REPOSITORY']}/{path}"]
    )
    return json.loads(response) if response else None


def current(run, repo, request):
    branch, sha, event = run["head_branch"], run["head_sha"], run["event"]
    if event == "push" and branch == "main":
        if request("git/ref/heads/main")["object"]["sha"] != sha:
            return False
    elif event == "pull_request":
        query = urlencode(dict(state="open", base="main", head=repo.split("/")[0] + ":" + branch))
        pulls = request("pulls?" + query)
        if len(pulls) != 1:
            return False
        head = pulls[0]["head"]
        if head["repo"]["full_name"] != repo or head["sha"] != sha or head["ref"] != branch:
            return False
    else:
        return False
    query = urlencode(dict(event=event, branch=branch, per_page=1))
    latest = request("actions/workflows/ci.yml/runs?" + query)["workflow_runs"]
    return len(latest) == 1 and latest[0]["id"] == run["id"]


def recover(run, repo, request=api):
    attempt = run["run_attempt"]
    if (run["path"] != ".github/workflows/ci.yml" or run["status"] != "completed"
            or run["conclusion"] != "failure" or attempt not in (1, 2)
            or (run.get("head_repository") or {}).get("full_name") != repo
            or run["event"] not in ("pull_request", "push")):
        return "not eligible"
    base = f"actions/runs/{run['id']}"
    result = request(base + "/jobs?filter=latest&per_page=100")
    jobs = result["jobs"]
    if len(jobs) != result["total_count"]:
        return "incomplete job list"
    blocked = []
    aggregate = False
    for job in jobs:
        if job["status"] != "completed" or job["run_id"] != run["id"]:
            return "inconsistent job state"
        if job["conclusion"] in ("success", "skipped"):
            continue
        if job["run_attempt"] != attempt:
            return "stale job"
        if job["name"] == "ci-required" and job["conclusion"] == "failure":
            aggregate = True
            continue
        if (job["conclusion"] != "cancelled" or job.get("runner_id") != 0
                or job.get("steps") != [] or len(job["labels"]) != 1
                or job["labels"][0] not in APPLE.get(job["name"], ())):
            return "independent failure or started job"
        notes = request(f"check-runs/{job['id']}/annotations?per_page=100")
        if len(notes) >= 100 or [n["message"] for n in notes if n["annotation_level"] != "notice"] != [CAPACITY]:
            return "allocation failure not confirmed"
        blocked.append(job["id"])
    if not blocked or not aggregate or not current(run, repo, request):
        return "no current capacity failure"
    # A delayed event or an operator retry may have changed this run during inspection.
    live = request(base)
    if any(live[k] != run[k] for k in ("id", "workflow_id", "head_sha", "head_branch",
                                       "run_attempt", "event", "status", "conclusion")):
        return "superseded"
    request(base + "/rerun-failed-jobs", "POST")
    return f"retry requested for {blocked} and dependents (attempt {attempt + 1}/3)"


if __name__ == "__main__":
    payload = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text())
    print(recover(payload["workflow_run"], os.environ["GITHUB_REPOSITORY"]))
