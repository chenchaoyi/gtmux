"""Exercise scope boundaries, real git rename semantics and false-green guards."""
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import ci

ROOT = Path(__file__).resolve().parents[1]


class ScopeTests(unittest.TestCase):
    def test_unit_test_scope_requires_immutable_product_exclusion(self):
        path = "mobileapp/src/screens/HQ.test.tsx"
        self.assertIn("android-emulator", ci.classify([path])["selected"])
        self.assertEqual(ci.classify([path], unit_test_isolation=True)["selected"], ["mobile"])
        for extra in ["mobileapp/e2e/fake-serve/server.ts", "mobileapp/src/ui/Composer.tsx"]:
            self.assertIn("android-emulator", ci.classify([path, extra], unit_test_isolation=True)["selected"])
        for extra in ["tests/contracts/http-contract.json", "mobileapp/metro.config.js", "mobileapp/package-lock.json"]:
            self.assertTrue(ci.classify([path, extra], unit_test_isolation=True)["full"])
        self.assertFalse(ci.confirmed_unit_test_isolation("bad-ref"))
        with patch("ci.subprocess.run", side_effect=OSError("unavailable")):
            self.assertFalse(ci.confirmed_unit_test_isolation("a" * 40))
        with patch("ci.subprocess.run") as read:
            read.return_value.stdout = (ROOT / "mobileapp/metro.config.js").read_bytes()
            self.assertTrue(ci.confirmed_unit_test_isolation("a" * 40))
            self.assertEqual(read.call_args.args[0], ["git", "show", "a" * 40 + ":mobileapp/metro.config.js"])
            read.return_value.stdout = b"resolver proof was changed"
            self.assertFalse(ci.confirmed_unit_test_isolation("a" * 40))

    def test_docs_only_and_mixed_changes(self):
        self.assertEqual(ci.classify(["docs/phone.zh.md", "README.md"])["selected"], [])
        plan = ci.classify(["docs/phone.md", "macapp/Sources/GtmuxBar/MenuView.swift"])
        self.assertEqual(plan["selected"], ["menubar"])
        self.assertEqual(set(ci.classify(["macapp/Tests/GtmuxBarTests/MenuTests.swift",
                                         "internal/server/web/style.css"])["selected"]),
                         {"menubar", "web", "test"})

    def test_reviewed_test_records_are_policy_only_without_hiding_test_changes(self):
        records = ["docs/test/catalogue.json", "docs/test/implementations.json", "docs/test/CASES.csv",
                   "docs/test/cases/L1.csv", "docs/test/cases/M.csv", "docs/test/designs/example-20261105.json"]
        self.assertEqual(ci.classify(records)["selected"], [])
        self.assertEqual(ci.classify(records + ["internal/radar/agents_test.go"])["selected"], ["test"])
        for path in ["docs/test/designs/script.py", "docs/test/catalogue.js", "docs/test/cases/unknown.csv"]:
            self.assertTrue(ci.classify([path])["full"])

    def test_harness_instructions_and_openspec_skills_are_policy_only(self):
        docs = [
            "AGENTS.md",
            "CLAUDE.md",
            "GEMINI.md",
            "openspec/config.yaml",
            "openspec/changes/foo-bar/.openspec.yaml",
            "openspec/changes/archive/2026-11-27-foo-bar/.openspec.yaml",
            ".agents/skills/.openspec-target",
            ".agents/skills/openspec/SKILL.md",
            ".agents/skills/openspec/references/answers.md",
            ".agents/skills/openspec-propose/SKILL.md",
            ".claude/skills/openspec/SKILL.md",
            ".claude/skills/openspec-propose/SKILL.md",
            "scripts/openspec_check.py",
            "scripts/openspec_check_test.py",
            "scripts/workflow_guard.py",
            "scripts/workflow_guard_test.py",
            "scripts/test_design.py",
            "scripts/check-comment-language.py",
        ]
        self.assertEqual(ci.classify(docs)["selected"], [])
        self.assertEqual(ci.classify(["scripts/check-design.sh", "scripts/vulncheck.sh"])["selected"], ["test"])
        for path in [".agents/skills/openspec-propose/run.sh", ".agents/hooks.json", ".claude/settings.json",
                     "openspec/changes/foo/other.yaml", "scripts/unknown_helper.py"]:
            self.assertTrue(ci.classify([path])["full"])

    def test_RWN_002_release_source_guard_scripts_are_policy_only(self):
        plan = ci.classify(["scripts/macos_release_source.py", "scripts/macos_release_source_test.py"])
        self.assertFalse(plan["full"])
        self.assertEqual(plan["selected"], [])

    def test_MDH_003_mobile_delivery_handoff_scripts_are_policy_only(self):
        plan = ci.classify([
            "mobileapp/scripts/deliver-mobile-package.py",
            "mobileapp/scripts/deliver_mobile_package_test.py",
        ])
        self.assertFalse(plan["full"])
        self.assertEqual(plan["selected"], [])

    def test_WFH_002_mobile_release_metadata_and_web_shared_boundaries(self):
        self.assertEqual(set(ci.classify(["mobileapp/release-notes/1.0.206.srchash",
                                          "mobileapp/ios/GtmuxMobile.xcodeproj/project.pbxproj"])["selected"]),
                         {"mobile", "ios-native"})
        self.assertEqual(set(ci.classify(["mobileapp/release-notes/android.json"])["selected"]),
                         ci.ANDROID_JOBS | {"mobile"})
        self.assertEqual(set(ci.classify(["mobileapp/src/ui/LiveProgress.tsx"])["selected"]),
                         ci.ANDROID_JOBS | {"mobile", "ios-native"})
        for shared in ["mobileapp/src/ui/term.ts", "mobileapp/src/ui/codeReading.ts",
                       "mobileapp/src/documents/references.ts", "mobileapp/src/trace/model.ts",
                       "mobileapp/src/ui/participantPresentation.json"]:
            with self.subTest(shared=shared):
                self.assertEqual(set(ci.classify([shared])["selected"]),
                                 ci.ANDROID_JOBS | {"mobile", "web", "ios-native"})

    def test_shared_or_unknown_impact_is_full(self):
        for path in ["api/contract.md", "tests/contracts/http-contract.json", "assets/agent-icons/codex.png",
                     "go.mod", "go.sum", ".github/workflows/ci.yml", "scripts/ci.py", "scripts/ci_test.py",
                     "new-component/code.ts", "mobileapp/package-lock.json", "macapp/Package.swift",
                     "mobileapp/.ruby-version", "mobileapp/ios/Podfile",
                     "mobileapp/src/api/client.ts",
                     "tunnel-worker/src/index.ts", "macapp/unclassified/foo.bin", "../docs/foo.md", "/docs/foo.md"]:
            with self.subTest(path=path):
                self.assertEqual(set(ci.classify([path])["selected"]), set(ci.JOBS))
        self.assertTrue(ci.classify([])["full"])

    def test_recognized_modules_include_consumers(self):
        self.assertEqual(ci.classify(["internal/radar/agents_test.go"])["selected"], ["test"])
        self.assertEqual(set(ci.classify(["cmd/gtmux/main.go", "internal/radar/agents.go",
                                          "internal/hq/playbook/en/workspace.md",
                                          "internal/knowledge/testdata/golden/out.md"])["selected"]),
                         {"test", "cross-build"})
        self.assertEqual(set(ci.classify(["relay/apns.go", "internal/relay/client.go"])["selected"]),
                         {"test", "cross-build", "relay-worker"})
        self.assertEqual(set(ci.classify(["internal/artifact/store.go"])["selected"]),
                         {"test", "cross-build", "menubar", "web"})
        self.assertEqual(set(ci.classify(["internal/server/server.go"])["selected"]),
                         {"test", "cross-build", "web", "mobile", "menubar"})
        self.assertEqual(set(ci.classify(["mobileapp/src/components/Chat.tsx"])["selected"]),
                         ci.ANDROID_JOBS | {"mobile", "ios-native"})
        self.assertEqual(set(ci.classify(["mobileapp/ios/GtmuxWidget/Widget.swift"])["selected"]),
                         {"mobile", "ios-native"})
        self.assertEqual(set(ci.classify(["relay-worker/src/index.ts"])["selected"]),
                         ci.ANDROID_JOBS | {"relay-worker", "test", "mobile"})

    def test_nul_parser_preserves_names_and_old_rename_path(self):
        names = ci.parse_diff(b"R100\0internal/radar/a.go\0docs/a.md\0D\0docs/deleted.md\0M\0docs/\xe4\xb8\xad\xe6\x96\x87\n$(oops).md\0")
        self.assertEqual(names[-1], "docs/中文\n$(oops).md")
        self.assertEqual(set(ci.classify(names)["selected"]), {"test", "cross-build"})
        self.assertTrue(ci.classify(ci.parse_diff(b"R100\0api/contract.md\0docs/a.md\0"))["full"])
        for value in [b"M\0foo", b"R100\0foo\0", b"U\0foo\0", b"M\0\0", b"M\0\xff\0"]:
            with self.subTest(value=value), self.assertRaises((ValueError, UnicodeError)):
                ci.parse_diff(value)

    def test_actual_git_rename_deletion_and_symlink(self):
        with tempfile.TemporaryDirectory(prefix="gtmux-ci-test-") as temp:
            def git(*args):
                return subprocess.check_output(["git", "-C", temp, *args], stderr=subprocess.DEVNULL).decode().strip()
            git("init"); git("config", "user.email", "ci@example.invalid"); git("config", "user.name", "CI")
            source = Path(temp, "internal/radar"); source.mkdir(parents=True)
            Path(source, "a.go").write_text("package radar\n")
            git("add", "."); git("commit", "-m", "base"); base = git("rev-parse", "HEAD")
            Path(temp, "docs").mkdir()
            Path(source, "a.go").rename(Path(temp, "docs/a.md"))
            git("add", "."); git("commit", "-m", "rename"); head = git("rev-parse", "HEAD")
            real_run = subprocess.run
            with patch("ci.subprocess.run", wraps=real_run) as run:
                # Resolve refs in the isolated repo without changing the process cwd.
                run.side_effect = lambda *args, **kwargs: real_run(*args, cwd=temp, **kwargs)
                paths = ci.changed_files(base, head, "pull_request")
                self.assertEqual(set(paths), {"internal/radar/a.go", "docs/a.md"})
                self.assertEqual(set(ci.classify(paths)["selected"]), {"test", "cross-build"})
                Path(temp, "docs/a.md").unlink()
                git("add", "."); git("commit", "-m", "delete"); deleted = git("rev-parse", "HEAD")
                self.assertEqual(ci.changed_files(head, deleted, "push"), ["docs/a.md"])
                Path(temp, "docs/link.md").symlink_to("../../outside")
                git("add", "."); git("commit", "-m", "symlink")
                with self.assertRaisesRegex(ValueError, "Symbolic-link"):
                    ci.changed_files(deleted, git("rev-parse", "HEAD"), "push")

    def test_missing_refs_force_full_cli_outputs(self):
        with tempfile.TemporaryDirectory() as temp:
            output, summary = Path(temp, "outputs"), Path(temp, "summary")
            env = {**os.environ, "GITHUB_OUTPUT": str(output), "GITHUB_STEP_SUMMARY": str(summary)}
            result = subprocess.run(["python3", str(ROOT / "scripts/ci.py"), "plan", "--event", "pull_request",
                                     "--base", "missing", "--head", "0" * 40], env=env, capture_output=True, text=True, check=True)
            self.assertTrue(json.loads(result.stdout)["full"])
            for flag in ci.JOBS.values():
                self.assertIn(flag + "=true\n", output.read_text())
            self.assertIn("Cannot confirm diff", summary.read_text())

    def test_workflow_jobs_cannot_grow_outside_aggregation(self):
        text = (ROOT / ".github/workflows/ci.yml").read_text().split("jobs:\n", 1)[1]
        jobs = set(re.findall(r"^  ([\w-]+):$", text, re.M))
        self.assertEqual(jobs, set(ci.JOBS) | {"scope", "quality", "ci-required"})
        gate = text.split("  ci-required:\n", 1)[1]
        self.assertIn("if: always()", gate)
        for job in set(ci.JOBS) | {"scope", "quality"}:
            self.assertIn(job, gate.split("steps:", 1)[0])
        for job, flag in ci.JOBS.items():
            block = re.split(r"\n  \S", text.split("  " + job + ":\n", 1)[1], maxsplit=1)[0]
            self.assertIn("needs.scope.outputs." + flag + " == 'true'", block)

    def test_unsigned_ios_preserves_arm64_target_and_verifies_products(self):
        text = (ROOT / ".github/workflows/ci.yml").read_text()
        block = text.split("  ios-native:\n", 1)[1].split("  relay-worker:\n", 1)[0]
        self.assertIn("runs-on: macos-15\n", block)
        self.assertIn("DEVELOPER_DIR: /Applications/Xcode_26.3.app/Contents/Developer", block)
        self.assertIn('test "$(uname -m)" = arm64', block)
        self.assertIn("Verify actual ARM64 app and extension products", block)
        self.assertIn("ARCHS=arm64 ONLY_ACTIVE_ARCH=NO CODE_SIGNING_ALLOWED=NO", block)
        self.assertNotIn("ARCHS=\"$(uname -m)\"", block)
        for target in ("GtmuxMobile", "usage_widget_targets_test.rb"):
            self.assertIn(target, block)

    def test_android_package_is_built_once_and_both_devices_use_its_output(self):
        text = (ROOT / ".github/workflows/ci.yml").read_text()
        build, rest = text.split("  android-native:\n", 1)[1].split("  android-phone-shards:\n", 1)
        phone_shards, rest = rest.split("  android-phone:\n", 1)
        phone, rest = rest.split("  android-emulator-shards:\n", 1)
        tablet_shards, rest = rest.split("  android-emulator:\n", 1)
        tablet = rest.split("  web:\n", 1)[0]
        action = (ROOT / ".github/actions/android-emulator/action.yml").read_text()
        self.assertEqual(text.count(":app:assembleQa"), 1)
        self.assertIn("device: phone", phone_shards)
        self.assertIn("shard: [1, 2]", phone_shards)
        self.assertIn("fail-fast: false", phone_shards)
        self.assertIn("name: Android phone emulator flows\n", phone)
        self.assertIn("always() && needs.scope.outputs.android == 'true'", phone)
        self.assertIn("default: '0'", action)
        self.assertIn("device: tablet", tablet_shards)
        self.assertIn("shard: [1, 2]", tablet_shards)
        self.assertIn("fail-fast: false", tablet_shards)
        self.assertIn("steps.package.outputs.name", build)
        self.assertIn("steps.package.outputs.receipt", build)
        for job in (phone_shards, tablet_shards):
            self.assertIn("uses: ./.github/actions/android-emulator", job)
            self.assertIn("needs.android-native.outputs.package", job)
            self.assertIn("needs.android-native.outputs.receipt", job)
        self.assertIn("android_ci_package.py verify", action)
        self.assertIn("android_ci_results.py select", action)
        self.assertIn("unset GTMUX_ANDROID_E2E_ONLY", action)
        self.assertIn("android_ci_results.py verify-lane", action)
        self.assertIn("name: Android tablet emulator flows\n", tablet)
        for summary in (phone, tablet):
            self.assertIn("always() && needs.scope.outputs.android == 'true'", summary)
            self.assertIn("needs.android-native.outputs.receipt", summary)
            self.assertIn("android_ci_results.py resolve", summary)
            self.assertIn("android_ci_results.py verify", summary)
        required = text.split("  ci-required:\n", 1)[1]
        needs = re.search(r"needs: \[([^\]]+)", required)[1].split(", ")
        self.assertTrue(ci.ANDROID_JOBS.issubset(needs))

    def test_android_receipt_retention_spans_reruns_and_names_the_producer(self):
        workflow = (ROOT / ".github/workflows/ci.yml").read_text()
        action = (ROOT / ".github/actions/android-emulator/action.yml").read_text()
        coverage, diagnostics = action.split("    - name: Preserve successful shard coverage\n", 1)[1].split(
            "    - name: Preserve synthetic emulator evidence\n", 1)
        self.assertIn("if: inputs.shard != '0'", coverage)
        self.assertIn("retention-days: 35", coverage)
        self.assertIn("retention-days: 7", diagnostics)
        self.assertRegex(workflow, r"if-no-files-found: error\n          retention-days: 7")
        self.assertIn("retry the phone summary", workflow)
        self.assertIn("retry the tablet summary", workflow)
        self.assertIn("rerun Android $ANDROID_DEVICE emulator shard $shard", workflow)
        self.assertIn("rerun Android QA build and native policies", workflow)


class ResultTests(unittest.TestCase):
    def results(self, selected):
        return {name: {"result": "success" if name in selected or name in {"scope", "quality"} else "skipped"}
                for name in ("scope", "quality", *ci.JOBS)}

    def test_docs_can_skip_heavy_jobs_but_require_quality(self):
        plan = ci.classify(["README.md"]); needs = self.results([])
        self.assertEqual(ci.verdict(plan, needs), [])
        needs["quality"]["result"] = "skipped"
        self.assertTrue(ci.verdict(plan, needs))

    def test_missing_skipped_failed_cancelled_required_job_never_green(self):
        plan = ci.classify(["api/contract.md"])
        self.assertEqual(ci.verdict(plan, self.results(ci.JOBS)), [])
        for name in ("scope", "quality", *ci.JOBS):
            for result in (None, "skipped", "failure", "cancelled"):
                with self.subTest(name=name, result=result):
                    needs = self.results(ci.JOBS); needs[name] = {"result": result}
                    self.assertTrue(ci.verdict(plan, needs))

    def test_android_aggregation_requires_the_entire_job_family(self):
        self.assertEqual(ci.ANDROID_JOBS, {
            "android-native", "android-phone-shards", "android-phone",
            "android-emulator-shards", "android-emulator",
        })
        for missing in ci.ANDROID_JOBS:
            with self.subTest(missing=missing):
                partial = ci.ANDROID_JOBS - {missing}
                self.assertTrue(ci.verdict({"selected": sorted(partial), "full": False}, self.results(partial)))

    def test_bad_plans_or_unselected_failure_are_rejected(self):
        for plan in (None, {}, {"selected": ["unknown"], "full": False},
                     {"selected": [], "full": True}, {"selected": [{}], "full": False},
                     {"selected": [], "full": "false"}, {"selected": ["test", "test"], "full": False}):
            self.assertTrue(ci.verdict(plan, self.results([])))
        needs = self.results([]); needs["web"]["result"] = "failure"
        self.assertTrue(ci.verdict(ci.classify(["README.md"]), needs))


class MacHostContractTests(unittest.TestCase):
    def test_mac_host_keeps_both_architectures_and_native_checks(self):
        root = Path(__file__).resolve().parents[1]
        workflow = (root / ".github/workflows/ci.yml").read_text()
        block = workflow.split("  menubar:\n", 1)[1].split("\n  ci-required:", 1)[0]
        self.assertIn("runs-on: macos-26", block)
        self.assertIn("DEVELOPER_DIR: /Applications/Xcode_26.6.app/Contents/Developer", block)
        self.assertIn('test "$(uname -m)" = arm64', block)
        self.assertNotIn("swift build -c release", block)
        self.assertIn("GTMUX_UNIVERSAL: '1'", block)
        self.assertIn("bash macapp/build.sh", block)
        self.assertIn("lipo -archs", block)
        self.assertIn("swift test --package-path shared/UsageWidgets", block)
        self.assertIn("swift test --parallel --num-workers 1", block)
        self.assertIn("./scripts/check-design.sh", block)
        # The pinned standard iOS image remains ARM, never the Intel Mac host.
        ios = workflow.split("  ios-native:\n", 1)[1].split("\n  relay-worker:", 1)[0]
        self.assertIn("runs-on: macos-15\n", ios)

    def test_ios_delivery_and_store_assets_pin_arm_toolchain_and_sha_actions(self):
        root = Path(__file__).resolve().parents[1]
        text = (root / ".github/workflows/ios-test-delivery.yml").read_text()
        block = text.split("  delivery:\n", 1)[1]
        self.assertIn("runs-on: macos-15\n", block)
        self.assertIn("DEVELOPER_DIR: /Applications/Xcode_26.3.app/Contents/Developer", block)
        self.assertIn('test "$(uname -m)" = arm64', block)
        self.assertIn("environment: ios-test-delivery", block)
        self.assertIn("hosted-signing.rb", block)
        self.assertIn("CODE_SIGN_IDENTITY='Apple Distribution'", block)
        self.assertNotIn("continue-on-error:", block)

        store = (root / ".github/workflows/ios-store-assets.yml").read_text()
        self.assertNotIn("macos-latest", store)
        self.assertIn("runs-on: macos-15\n", store)
        self.assertIn("DEVELOPER_DIR: /Applications/Xcode_26.3.app/Contents/Developer", store)

        # Every third-party action across workflows and composite actions must be SHA-pinned,
        # and Node setup steps must agree on Node 24 LTS.
        workflow_files = [*sorted((root / ".github/workflows").glob("*.yml")),
                          root / ".github/actions/android-emulator/action.yml"]
        for wf in workflow_files:
            body = wf.read_text()
            for ref in re.findall(r"^\s*-?\s*uses:\s*([^\s#]+)", body, re.M):
                if ref.startswith("./"):
                    continue
                with self.subTest(workflow=wf.name, action=ref):
                    self.assertRegex(ref, r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40}$")
            for node_ver in re.findall(r"node-version:\s*'([^']+)'", body):
                with self.subTest(workflow=wf.name, node_version=node_ver):
                    self.assertEqual(node_ver, "24")

    def test_ENG_001_workflow_timeouts_and_design_gates(self):
        root = Path(__file__).resolve().parents[1]
        ci_wf = (root / ".github/workflows/ci.yml").read_text()
        self.assertIn("cancel-in-progress: ${{ github.event_name == 'pull_request' }}", ci_wf)

        rel_wf = (root / ".github/workflows/release.yml").read_text()
        self.assertGreaterEqual(rel_wf.count("timeout-minutes:"), 3)
        self.assertIn("timeout-minutes: 10", (root / ".github/workflows/ios-test-delivery.yml").read_text())
        self.assertIn("timeout-minutes: 10", (root / ".github/workflows/ios-store-assets.yml").read_text())

        design = (root / "scripts/check-design.sh").read_text()
        self.assertNotIn('fail "the Live Activity card moved', design)
        self.assertIn('/`uninstall`\\./{exit}', design)
        self.assertIn('docs/cli.zh.md', design)
        for gen in (
            "gen-document-style.cjs",
            "gen-code-format.cjs",
            "gen-reading-web.cjs",
            "gen-conversation-web.cjs",
            "gen-trace-web.cjs",
        ):
            self.assertIn(gen, design)
            self.assertIn(gen, ci_wf)

        boundaries = (root / "scripts/import-boundaries.sh").read_text()
        for rule in ("check radar hq app", "check hq app", "check dispatchbridge hq radar app"):
            self.assertIn(rule, boundaries)


if __name__ == "__main__":
    unittest.main()
