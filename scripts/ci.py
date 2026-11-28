#!/usr/bin/env python3
"""Conservative change selection and fail-closed CI result aggregation."""
import argparse
import hashlib
import json
import os
from pathlib import PurePosixPath
import re
import subprocess
import sys


ANDROID_JOBS = {
    "android-native",
    "android-phone-shards",
    "android-phone",
    "android-emulator-shards",
    "android-emulator",
}
JOBS = {
    "test": "core", "cross-build": "cross", "mobile": "mobile", "web": "web",
    "menubar": "menubar", "relay-worker": "relay", "tunnel-worker": "tunnel",
    "ios-native": "ios", **dict.fromkeys(sorted(ANDROID_JOBS), "android"),
}
DOC_FILES = {"README.md", "README.zh.md", "CONTRIBUTING.md", "SECURITY.md", "LICENSE",
             "AGENTS.md", "CLAUDE.md", "GEMINI.md", "openspec/config.yaml",
             ".github/pull_request_template.md"}
QUALITY_ONLY_SCRIPTS = {
    "scripts/openspec_check.py", "scripts/openspec_check_test.py",
    "scripts/workflow_guard.py", "scripts/workflow_guard_test.py",
    "scripts/check-comment-language.py", "scripts/check_comment_language_test.py",
    "scripts/test_design.py", "scripts/test_design_test.py",
    "scripts/check_private_source.py", "scripts/check_private_source_test.py",
    "scripts/check_delivery_retention.py", "scripts/check_delivery_retention_test.py",
    "scripts/macos_release_source.py", "scripts/macos_release_source_test.py",
    "mobileapp/scripts/deliver-mobile-package.py", "mobileapp/scripts/deliver_mobile_package_test.py",
}
GO_GATE_SCRIPTS = {
    "scripts/check-design.sh", "scripts/import-boundaries.sh",
    "scripts/vulncheck.sh", "scripts/vulncheck_test.py",
    "scripts/check_go_security.py", "scripts/check_go_security_test.py",
}
WEB_SHARED_MOBILE_PATHS = {
    "mobileapp/src/documents/references.ts",
    "mobileapp/src/screens/promptIdentityCases.json",
    "mobileapp/src/ui/ActionIcon.tsx",
    "mobileapp/src/ui/ActivityIcon.tsx",
    "mobileapp/src/ui/SettingsIcons.tsx",
    "mobileapp/src/ui/activity.ts",
    "mobileapp/src/ui/codeFormatting.ts",
    "mobileapp/src/ui/codeReading.ts",
    "mobileapp/src/ui/codexPinned.ts",
    "mobileapp/src/ui/codexPinnedCases.json",
    "mobileapp/src/ui/diffModel.ts",
    "mobileapp/src/ui/participantPresentation.json",
    "mobileapp/src/ui/term.ts",
    "mobileapp/src/ui/toolPresentation.ts",
}
DOC_IMAGES = {".png", ".jpg", ".jpeg", ".webp", ".gif"}


def web_shared_mobile(path):
    return path in WEB_SHARED_MOBILE_PATHS or (
        path.startswith("mobileapp/src/trace/") and
        not path.endswith((".test.ts", ".test.tsx")) and
        PurePosixPath(path).suffix in {".ts", ".tsx", ".js", ".cjs", ".json"}
    )


def document(path):
    p = PurePosixPath(path)
    test_record = bool(re.fullmatch(r'docs/test/(?:catalogue\.json|implementations\.json|CASES\.csv|cases/(?:L[1-4]|G|M)\.csv|designs/[a-z0-9][a-z0-9-]*\.json)', path))
    openspec_meta = bool(re.fullmatch(r'openspec/(?:changes/(?:archive/)?[a-z0-9][a-z0-9-]*/)?\.openspec\.yaml', path))
    openspec_skill = bool(
        re.fullmatch(r'(?:\.agents|\.claude)/skills/openspec(?:-[a-z0-9-]+)?/(?:SKILL\.md|references/[a-z0-9-]+\.md)', path) or
        path == '.agents/skills/.openspec-target'
    )
    return (test_record or openspec_meta or openspec_skill or path in DOC_FILES or path in QUALITY_ONLY_SCRIPTS or
            (path.startswith(("docs/", "openspec/")) and
             (p.suffix == ".md" or (path.startswith("docs/") and p.suffix in DOC_IMAGES))) or
            (path.startswith(("mobileapp/", "macapp/", "relay-worker/", "tunnel-worker/")) and p.suffix == ".md") or
            (path.startswith(("mobileapp/fastlane/metadata/", "mobileapp/release-notes/")) and p.suffix == ".txt"))


def confirmed_unit_test_isolation(head):
    """Proof is immutable source, not a PR label or filename-only assumption.

    Metro refuses these tests even if product code tries to import one. A changed
    resolver (or unreadable revision) cannot silently inherit this exemption.
    E2E/fake servers, shared fixtures, dependencies and configs never qualify.
    """
    if not re.fullmatch(r"[0-9a-f]{40}", head or ""):
        return False
    try:
        source = subprocess.run(["git", "show", head + ":mobileapp/metro.config.js"],
                                check=True, capture_output=True).stdout
    except (OSError, subprocess.CalledProcessError):
        return False
    return hashlib.sha256(source).hexdigest() == "5c8073c6156d2a6db9c795705f70f82c21df119475c02f0f86dab7765bb29d1f"


def classify(paths, force_reason=None, unit_test_isolation=False):
    selected, reasons = set(), []
    full = bool(force_reason) or not paths
    if full:
        reasons.append(force_reason or "No reliable changed-file list; run everything.")
    for path in paths:
        # Paths are data, never shell fragments. Malformed or unrecognized data broadens.
        if not isinstance(path, str) or not path or ".." in PurePosixPath(path).parts or path.startswith("/"):
            full = True
            reasons.append("Unrecognized path; run everything.")
        elif document(path):
            reasons.append("Documentation: " + json.dumps(path))
        elif path in GO_GATE_SCRIPTS:
            selected.add("test")
            reasons.append("Go and architecture gate script: " + json.dumps(path))
        elif path.startswith(("internal/server/web/", "tests/web/")):
            selected.update(("test", "web"))
            reasons.append("Web assets/tests and embedded-server regression tests: " + json.dumps(path))
        elif path.startswith(("cmd/", "internal/", "relay/")) and path.endswith("_test.go"):
            selected.add("test")
            reasons.append("Go tests only: " + json.dumps(path))
        elif path.startswith(("relay/", "internal/relay/")) and PurePosixPath(path).suffix == ".go":
            selected.update(("test", "cross-build", "relay-worker"))
            reasons.append("Go push-relay reference and Cloudflare relay payload guard: " + json.dumps(path))
        elif path.startswith("internal/server/") and PurePosixPath(path).suffix == ".go":
            selected.update(("test", "cross-build", "web", "mobile", "menubar"))
            reasons.append("HTTP/SSE server and its Web/RN/menu-bar consumers: " + json.dumps(path))
        elif path.startswith("internal/artifact/") and PurePosixPath(path).suffix == ".go":
            selected.update(("test", "cross-build", "menubar", "web"))
            reasons.append("Conversation document store and desktop/Web preview consumers: " + json.dumps(path))
        elif ((path.startswith(("cmd/", "internal/")) and PurePosixPath(path).suffix == ".go") or
              (path.startswith("internal/hq/playbook/") and PurePosixPath(path).suffix == ".md") or
              (path.startswith("internal/") and not path.startswith("internal/server/") and "/testdata/" in path)):
            selected.update(("test", "cross-build"))
            reasons.append("Go CLI/core package (HTTP wire contract pinned in Go tests): " + json.dumps(path))
        elif re.fullmatch(r"mobileapp/release-notes/[0-9]+\.[0-9]+\.[0-9]+\.srchash", path):
            selected.update(("mobile", "ios-native"))
            reasons.append("Apple release-notes source hash stamp: " + json.dumps(path))
        elif path == "mobileapp/release-notes/android.json":
            selected.update(ANDROID_JOBS | {"mobile"})
            reasons.append("Android release-notes archive: " + json.dumps(path))
        elif path == "mobileapp/ios/GtmuxMobile.xcodeproj/project.pbxproj":
            selected.update(("mobile", "ios-native"))
            reasons.append("iOS Xcode project configuration: " + json.dumps(path))
        elif (unit_test_isolation and
              re.fullmatch(r"mobileapp/src/(?:[\w-]+/)*[\w.-]+\.test\.tsx?", path)):
            selected.add("mobile")
            reasons.append("Jest-only source excluded by pinned Metro resolver: " + json.dumps(path))
        elif path.startswith("mobileapp/src/api/"):
            full = True
            reasons.append("Shared HTTP contract consumer: " + json.dumps(path))
        elif web_shared_mobile(path):
            selected.update(ANDROID_JOBS | {"mobile", "web", "ios-native"})
            reasons.append("Web-shared mobile model/presentation source: " + json.dumps(path))
        elif path.startswith(("mobileapp/src/", "mobileapp/e2e/")) and PurePosixPath(path).suffix in {".ts", ".tsx", ".js", ".cjs"}:
            selected.update(ANDROID_JOBS | {"mobile", "ios-native"})
            reasons.append("Phone/iPad code and native compile: " + json.dumps(path))
        elif path.startswith("mobileapp/ios/") and PurePosixPath(path).suffix in {".swift", ".m", ".mm", ".h"}:
            selected.update(("mobile", "ios-native"))
            reasons.append("iOS native code and phone consumers: " + json.dumps(path))
        elif path.startswith(("macapp/Sources/", "macapp/Tests/")) and PurePosixPath(path).suffix == ".swift":
            selected.add("menubar")
            reasons.append("Menu-bar implementation/tests: " + json.dumps(path))
        elif path.startswith(("relay-worker/src/", "relay-worker/test/")) and PurePosixPath(path).suffix == ".ts":
            selected.update(ANDROID_JOBS | {"relay-worker", "test", "mobile"})
            reasons.append("Push Worker, Go reference and phone consumer: " + json.dumps(path))
        else:
            # Core/API, tunnel control plane, dependencies, CI/build/install machinery,
            # shared assets, new directories and unknown file types all reach this path.
            full = True
            reasons.append("Shared or uncertain impact; run everything: " + json.dumps(path))
    if full:
        selected = set(JOBS)
    # A Go-only test edit still runs the complete Go suite. Web/relay changes also
    # use that suite: dependency/package guesses must never hide a backend failure.
    return {"selected": sorted(selected), "full": full, "files": len(paths), "reasons": reasons[:30]}


def parse_diff(data):
    """Consume NUL-separated name-status records, including BOTH rename/copy paths."""
    parts = data.decode("utf-8", errors="strict").split("\0")
    if not parts or parts[-1] != "":
        raise ValueError("Incomplete git diff")
    parts.pop()
    paths, i = [], 0
    while i < len(parts):
        status = parts[i]; i += 1
        count = 2 if re.fullmatch(r"[RC][0-9]+", status) else 1
        if count == 1 and status not in {"A", "M", "D", "T"}:
            raise ValueError("Unknown git status")
        if i + count > len(parts) or any(not p for p in parts[i:i + count]):
            raise ValueError("Incomplete git paths")
        paths.extend(parts[i:i + count]); i += count
    return paths


def changed_files(base, head, event):
    if not all(re.fullmatch(r"[0-9a-f]{40}", ref or "") and set(ref) != {"0"} for ref in (base, head)):
        raise ValueError("Missing or invalid diff revisions")
    separator = "..." if event == "pull_request" else ".."
    revision = base + separator + head
    data = subprocess.run(["git", "diff", "--name-status", "-z", "--find-renames", revision], check=True, capture_output=True).stdout
    if len(data) > 1024 * 1024:
        raise ValueError("Diff too large to classify confidently")
    raw = subprocess.run(["git", "diff", "--raw", revision], check=True, capture_output=True).stdout
    if b":120000 " in raw or b" 120000 " in raw:
        raise ValueError("Symbolic-link change requires full checks")
    return parse_diff(data)


def verdict(plan, needs):
    if not isinstance(plan, dict) or not isinstance(plan.get("selected"), list) or not isinstance(needs, dict):
        return ["Missing or malformed CI plan"]
    if not all(isinstance(name, str) for name in plan["selected"]) or not isinstance(plan.get("full"), bool):
        return ["Invalid CI plan"]
    chosen = set(plan["selected"])
    if len(chosen) != len(plan["selected"]) or not chosen <= JOBS.keys() or (plan["full"] and chosen != JOBS.keys()):
        return ["Invalid CI plan"]
    if chosen & ANDROID_JOBS and not ANDROID_JOBS <= chosen:
        return ["Android build and both emulator checks must be selected together"]
    errors = []
    for name in ("scope", "quality", *JOBS):
        job = needs.get(name)
        result = job.get("result") if isinstance(job, dict) else None
        required = name in chosen or name in {"scope", "quality"}
        if (required and result != "success") or (not required and result not in {"success", "skipped"}):
            errors.append(f"{name}: {result or 'missing'} ({'required' if required else 'not selected'})")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    p = sub.add_parser("plan")
    p.add_argument("--base", default=os.environ.get("CI_BASE", ""))
    p.add_argument("--head", default=os.environ.get("CI_HEAD", ""))
    p.add_argument("--event", default=os.environ.get("CI_EVENT", ""))
    p.add_argument("--force-full", action="store_true")
    sub.add_parser("verify")
    args = parser.parse_args()
    if args.command == "verify":
        try:
            errors = verdict(json.loads(os.environ.get("CI_PLAN", "")), json.loads(os.environ.get("CI_RESULTS", "")))
        except (ValueError, TypeError, AttributeError):
            errors = ["Could not read CI plan/results"]
        for error in errors:
            print("CI failed: " + error, file=sys.stderr)
        return int(bool(errors))
    try:
        if args.force_full or args.event not in {"push", "pull_request"}:
            plan = classify([], "Manual or unsupported event; run everything.")
        else:
            plan = classify(changed_files(args.base, args.head, args.event),
                            unit_test_isolation=confirmed_unit_test_isolation(args.head))
    except (ValueError, UnicodeError, OSError, subprocess.CalledProcessError) as error:
        plan = classify([], "Cannot confirm diff; run everything (" + type(error).__name__ + ").")
    print(json.dumps(plan, indent=2))
    output = os.environ.get("GITHUB_OUTPUT")
    if output:
        with open(output, "a", encoding="utf-8") as f:
            f.write("plan=" + json.dumps(plan, separators=(",", ":")) + "\n")
            for flag in sorted(set(JOBS.values())):
                selected = any(job in plan["selected"] for job, value in JOBS.items() if value == flag)
                f.write(flag + "=" + str(selected).lower() + "\n")
    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary:
        with open(summary, "a", encoding="utf-8") as f:
            f.write("## Checks selected\n\nPolicy/docs and workflow validation always run.\n\n")
            f.write("| Check | Selected |\n| --- | --- |\n")
            for job in JOBS:
                f.write(f"| {job} | {'Run' if job in plan['selected'] else 'Not affected'} |\n")
            f.write("\n### Reasons\n\n")
            for reason in plan["reasons"]:
                f.write("- " + reason.replace("|", "\\|") + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
