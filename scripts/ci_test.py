"""Exercise scope boundaries, real git rename semantics and false-green guards."""
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import ci
import ci_recovery

ROOT = Path(__file__).resolve().parents[1]


class IOSProfileTests(unittest.TestCase):
    udid = '88888888-1111-2222-3333-444444444444'

    def test_VSR_001_migration_warning(self):
        import device_journeys as d
        for error in ('Data Migration Failed', 'Status=3, isTerminal=YES'):
            with patch.object(d, 'sim', side_effect=[error, '']) as sim, self.assertRaises(ValueError):
                d.prepare_simulator('device', 'app', lambda _: None)
            self.assertEqual([c.args[0] for c in sim.call_args_list], ['bootstatus', 'launch'])
            with patch.object(d, 'sim', side_effect=[error, 'com.apple.Preferences: 12', '', '', 'file.app']) as sim:
                d.prepare_simulator('device', 'app', lambda _: None)
            self.assertEqual([c.args[0] for c in sim.call_args_list],
                             ['bootstatus', 'launch', 'terminate', 'install', 'get_app_container'])

    def test_VSR_002_probe_cleanup(self):
        import device_journeys as d
        with patch.object(d, 'sim', side_effect=[self.udid, TimeoutError(), subprocess.CalledProcessError(1, 'shutdown'), '']) as sim, self.assertRaises(TimeoutError):
            d.probe_simulator(('runtime', 'model', 'version'))
        sim.assert_called_with('delete', self.udid, timeout=60)
        with patch.object(d, 'sim', side_effect=[self.udid, 'Finished', 'com.apple.Preferences: 42', '', '', '']) as sim:
            self.assertEqual(d.probe_simulator(('runtime', 'model', 'version')),
                             dict(model='model', version='version', launch=True, migrationWarning=False))
        sim.assert_called_with('delete', self.udid, timeout=60)
        with patch('sys.argv', ['journeys', 'ios', '--preflight']), patch.object(d, 'sim', return_value='{"runtimes":[]}'):
            with self.assertRaisesRegex(SystemExit, 'simctl list runtimes'):
                d.main()
        with patch('sys.argv', ['journeys', 'ios', '--probe']), patch.dict(os.environ, GITHUB_ACTIONS=''), \
                patch.object(d, 'targets', return_value={}), patch.object(d.shutil, 'disk_usage') as usage:
            usage.return_value.free = 4 * 1024**3 - 1
            with self.assertRaisesRegex(SystemExit, '4 GiB'):
                d.main()
        script = (ROOT / 'scripts/run-device-journeys.sh').read_text()
        self.assertLess(script.index('--preflight'), script.index('xcodebuild'))

    def test_VSR_003_disposable_lifecycle(self):
        import device_journeys as d
        selected = ('runtime', 'model', 'version')
        for invalid in ('', 'all', 'unavailable', self.udid + '\nextra'):
            with patch.object(d, 'sim', return_value=invalid) as sim, self.assertRaises(ValueError):
                d.probe_simulator(selected)
            sim.assert_called_once_with('create', 'gtmux-readiness', 'model', 'runtime')

        def command(*args, timeout=None):
            if args[0] == 'create':
                return self.udid
            if args[0] == 'bootstatus':
                raise ValueError('boot failure')
            self.assertEqual(timeout, 60)
            raise subprocess.TimeoutExpired(args[0], timeout)

        with tempfile.TemporaryDirectory() as out, patch.object(d.runpy, 'run_path', return_value={'progress': lambda *a, **k: None}), \
                patch.object(d, 'sim', side_effect=command) as sim, self.assertRaisesRegex(ValueError, 'boot failure'):
            d.ios_lane('iphone', 'app', Path(out), selected, [])
        self.assertEqual([c.args[0] for c in sim.call_args_list], ['create', 'bootstatus', 'shutdown', 'delete'])
        sim.assert_called_with('delete', self.udid, timeout=60)
        with patch.object(d, 'sim', side_effect=[self.udid, '', 'com.apple.Preferences: 2', '', '',
                                                subprocess.TimeoutExpired('delete', 60)]), self.assertRaises(subprocess.TimeoutExpired):
            d.probe_simulator(selected)

    def test_VSR_004_preflight_evidence(self):
        import device_journeys as d

        def output(args, **kwargs):
            if args[2] == 'bootstatus':
                return 'Data Migration Failed' if kwargs.get('stderr') == subprocess.STDOUT else ''
            return ''

        with patch.object(subprocess, 'check_output', side_effect=output) as run, self.assertRaisesRegex(ValueError, 'Settings'):
            d.prepare_simulator(self.udid, 'app', lambda _: None)
        self.assertEqual([c.args[0][2] for c in run.call_args_list], ['bootstatus', 'launch'])
        with patch('sys.argv', ['journeys', 'ios', '--preflight']):
            for invalid in ('{}', '{"runtimes":null}', '{"runtimes":[{}]}'):
                with patch.object(d, 'sim', return_value=invalid), self.assertRaisesRegex(SystemExit, 'simctl list'):
                    d.main()
            with patch.dict(os.environ, GITHUB_ACTIONS='false'), patch.object(d, 'targets', return_value={}), \
                    patch.object(d.shutil, 'disk_usage') as usage, self.assertRaisesRegex(SystemExit, '4 GiB'):
                usage.return_value.free = 4 * 1024**3 - 1
                d.main()

    def test_LSF_001_simulator_disk(self):
        import device_journeys as d

        gib = 1024**3
        with patch.dict(os.environ, GITHUB_ACTIONS='false'), patch.object(d, 'targets', return_value={}), \
                patch.object(d.shutil, 'disk_usage') as usage, patch('builtins.print'):
            usage.return_value.free = 4 * gib
            for flag in ('--preflight', '--probe'):
                with patch('sys.argv', ['journeys', 'ios', flag]):
                    d.main()

        for hosted, home, output, expected in (
                ('false', 4 * gib, 4 * gib, 'start'),
                ('false', 4 * gib - 1, 8 * gib, '4 GiB'),
                ('false', 8 * gib, 4 * gib - 1, '4 GiB'),
                ('true', 4 * gib, 8 * gib, 'start'),
                ('true', 8 * gib, 8 * gib - 1, '8 GiB')):
            with self.subTest(hosted=hosted, home=home, output=output), tempfile.TemporaryDirectory() as root:
                out = Path(root).resolve() / 'results'
                argv = ['journeys', 'ios', '--app', root, '--output', str(out)]
                with patch('sys.argv', argv), patch.dict(os.environ, GITHUB_ACTIONS=hosted, GITHUB_SHA='ref'), \
                        patch.object(d.sys, 'platform', 'darwin'), patch.object(d.shutil, 'which', return_value='xcrun'), \
                        patch.object(d, 'command', return_value='ref'), patch.object(d, 'targets', return_value={'iphone': ()}), \
                        patch.object(d.shutil, 'disk_usage', side_effect=lambda p: SimpleNamespace(
                            free={out: output, Path.home(): home}[p])), \
                        patch.object(d, 'ios_lane', side_effect=ValueError('start')) as lane, \
                        self.assertRaisesRegex(ValueError, expected):
                    d.main()
                self.assertEqual(lane.called, expected == 'start')

    def test_LHW_001_local_simulator_window(self):
        import device_journeys as d
        selected = ('runtime', 'model', 'version')
        for actions, override, expected in (
                ('', '', None), ('false', '0', None), ('', '1', '1'), ('true', '0', '1')):
            env = {'GITHUB_ACTIONS': actions, 'GTMUX_E2E_HEADLESS': override, 'GTMUX_E2E_UDID': 'stale'}
            with self.subTest(actions=actions, override=override), tempfile.TemporaryDirectory() as out, \
                    patch.dict(os.environ, env), patch.object(d, 'sim', side_effect=[self.udid, '', '']) as sim, \
                    patch.object(d.runpy, 'run_path', return_value={'progress': lambda *a, **k: None}), \
                    patch.object(d, 'prepare_simulator'), \
                    patch.object(d.subprocess, 'run', side_effect=subprocess.CalledProcessError(1, 'npm')) as run:
                with self.assertRaises(subprocess.CalledProcessError):
                    d.ios_lane('iphone', 'app', Path(out), selected, d.SMOKE, built_runtime='runtime')
                run.assert_called_once()
                self.assertIn('e2e/__tests__/smoke.test.ts', run.call_args.args[0])
                launch = run.call_args.kwargs['env']
                self.assertEqual(launch.get('GTMUX_E2E_HEADLESS'), expected)
                self.assertEqual(launch['GTMUX_E2E_UDID'], self.udid)
                sim.assert_called_with('delete', self.udid, timeout=60)

    def test_stable_devices(self):
        import device_journeys as d

        def runtime(version, *names, available=True):
            return dict(identifier='com.apple.CoreSimulator.SimRuntime.iOS-' + version, version=version,
                        isAvailable=available, supportedDeviceTypes=[
                            dict(name=n, identifier='com.apple.CoreSimulator.SimDeviceType.' + n.replace(' ', '-'))
                            for n in names])

        duo = runtime('27.3', 'iPhone Duo')
        regular = runtime('27.2', 'iPhone 16', 'iPhone 17 Pro', 'iPad Air')
        for order in ([duo, regular], [regular, duo]):
            info = dict(runtimes=[*order, runtime('28.0', 'iPhone 20', available=False)])
            self.assertTrue(d.target('iphone', info)[1].endswith('iPhone-17-Pro'))
            self.assertEqual(d.target('iphone', info, True)[1], d.DUO)
            self.assertTrue(d.target('ipad', info)[1].endswith('iPad-Air'))
        with self.assertRaises(RuntimeError):
            d.target('iphone', dict(runtimes=[duo]))
        with self.assertRaises(RuntimeError):
            d.target('iphone', dict(runtimes=[regular]), True)

    @staticmethod
    def cases(profile):
        import device_journeys as d
        return [dict(id=key, device=device, capture=shot + '.png', result='pass', sha256='a' * 64)
                for key, (device, shot) in d.required(profile).items()]

    def test_duo_is_manual_and_separate(self):
        import device_journeys as d
        rows = self.cases('duo')
        d.verify(rows, 'duo')
        with self.assertRaises(ValueError):
            d.verify(rows[:-1], 'duo')
        with self.assertRaises(ValueError):
            d.verify(rows)
        wf = (ROOT / '.github/workflows/ios-duo.yml').read_text()
        self.assertEqual(wf.split('on:\n', 1)[1].split('permissions:', 1)[0].strip(), 'workflow_dispatch:')
        self.assertIn('IOS_PROFILE: duo', wf)
        self.assertIn('journeys/ios-duo.json', wf)
        self.assertNotIn('acceptance-mobile-e2e', wf)
        self.assertNotIn('continue-on-error', wf)

    def test_pr_smoke_cannot_pass_full_verification(self):
        import device_journeys as d
        self.assertEqual(set(d.SMOKE), {'smoke', 'radar', 'send-feedback'})
        self.assertIn('composer-photo-markup', d.PROFILES['full']['iphone'])
        self.assertNotIn('composer-photo-markup', d.PROFILES['smoke']['iphone'])
        rows = self.cases('smoke')
        d.verify(rows, 'smoke')
        with self.assertRaises(ValueError):
            d.verify(rows)
        d.verify(self.cases('full'))
        wf = (ROOT / '.github/workflows/ci.yml').read_text().split('  ios-native:', 1)[1].split('  relay-worker:', 1)[0]
        self.assertIn("github.event_name == 'pull_request' && 'smoke' || 'full'", wf)
        self.assertIn('journeys/ios-smoke.json', wf)
        self.assertIn('journeys/mobile-e2e.json', wf)
        self.assertLess(wf.index('--preflight'), wf.index('npm ci'))
        self.assertIn('Compile app, Live Activity and notification extension', wf)


class ScopeTests(unittest.TestCase):
    def test_RCC_001_follow_up(self):
        import sys
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)

            def git(*args):
                return subprocess.check_output(['git', *args], cwd=root, text=True).strip()

            def commit(path, value):
                target = root / path
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_text(value)
                git('add', path)
                git('-c', 'user.name=Test', '-c', 'user.email=test@example.org',
                    '-c', 'commit.gpgsign=false', 'commit', '-qm', 'fixture')
                return git('rev-parse', 'HEAD')

            def plan(base, head, event='push'):
                args = [sys.executable, str(ROOT / 'scripts/ci.py'), 'plan',
                        '--event', event, '--base', base, '--head', head]
                env = dict(os.environ, GITHUB_OUTPUT='', GITHUB_STEP_SUMMARY='')
                return json.loads(subprocess.check_output(args, cwd=root, env=env, text=True))

            with patch.dict(os.environ):
                for key in ('GIT_DIR', 'GIT_INDEX_FILE', 'GIT_WORK_TREE'):
                    os.environ.pop(key, None)
                git('init', '-q')
                commit('docs/test/catalogue.json', json.dumps({'files': {'example': {'cases': []}}}))
                commit('docs/test/designs/example.json', json.dumps({'cases': [{'id': 'example'}]}))
                original = commit('mobileapp/src/version.ts', 'one')
                doc = commit('README.md', 'a')
                self.assertTrue(plan(original, doc)['full'])
                git('tag', 'v1.0.0', original)
                stamped = commit('mobileapp/src/version.ts', 'two')
                follow = commit('README.md', 'b')
                self.assertFalse(plan(stamped, follow, 'pull_request')['full'])
                git('tag', 'v1.0.1-rc1', stamped)
                candidate = plan(stamped, follow)
                self.assertEqual(set(candidate['selected']), set(ci.JOBS))
                self.assertIn('Full release verification', candidate['reasons'][-1])
                git('tag', 'v1.0.1', follow)
                after = commit('README.md', 'c')
                self.assertFalse(plan(follow, after)['full'])

    def test_VRJ_003_simulator_receipt_contract(self):
        workflow = (ROOT / '.github/workflows/ci.yml').read_text()
        native = workflow.split('  ios-native:', 1)[1].split('  relay-worker:', 1)[0]
        self.assertIn('Run iOS journeys', native)
        self.assertIn('acceptance-mobile-e2e-${{ github.run_attempt }}', native)
        self.assertIn('ios-journeys-${{ github.run_attempt }}', native)
        self.assertNotIn('continue-on-error', native)
        self.assertIn('device_journeys.py android', (ROOT / '.github/actions/android-emulator/action.yml').read_text())
        self.assertIn('device_journeys.py ios', (ROOT / 'scripts/run-device-journeys.sh').read_text())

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

    def test_ARP_001_release_metadata_only_scope_and_fail_closed(self):
        # The live generated releaseNotes.ts and android.json must satisfy the strict parser.
        self.assertTrue(ci._valid_release_notes_ts((ROOT / "mobileapp/src/releaseNotes.ts").read_text(encoding="utf-8")))
        self.assertTrue(ci._valid_android_release_notes_json((ROOT / "mobileapp/release-notes/android.json").read_text(encoding="utf-8")))

        with tempfile.TemporaryDirectory(prefix="gtmux-ci-relmeta-") as temp:
            def git(*args):
                return subprocess.check_output(["git", "-C", temp, *args], stderr=subprocess.DEVNULL).decode().strip()

            def write(rel, content):
                p = Path(temp, rel)
                p.parent.mkdir(parents=True, exist_ok=True)
                p.write_text(content, encoding="utf-8")

            git("init"); git("config", "user.email", "ci@example.invalid"); git("config", "user.name", "CI")
            valid_notes_ts = (
                "// Generated by scripts/gen-release-notes.sh from mobileapp/release-notes/ — do not edit by\n"
                "// hand. One entry per shipped version, NEWEST FIRST, so a user who skipped versions sees\n"
                "// every one they crossed. scripts/check-design.sh fails when this file and the archive\n"
                "// disagree; re-run mobileapp/scripts/set-version.sh to fix.\n\n"
                "/** One shipped version's user-facing notes, in both languages. */\n"
                "export interface ReleaseNote {\n"
                "  version: string;\n"
                "  en: string[];\n"
                "  zh: string[];\n"
                "}\n\n"
                "export const RELEASE_NOTES: ReleaseNote[] = [\n"
                "  {\n"
                "    version: '1.0.234',\n"
                "    en: [\n"
                "      '- Added URL autolinks.',\n"
                "    ],\n"
                "    zh: [\n"
                "      '- 新增链接自动识别。',\n"
                "    ],\n"
                "  },\n"
                "];\n"
            )
            valid_ver_ts = (
                "// Generated by scripts/set-version.sh from the selected release version — do not edit by\n"
                "// hand. Committed so a fresh checkout builds; the device-build regenerates it.\n"
                "export const APP_VERSION = '1.0.234';\n"
            )
            valid_android = json.dumps([{"version": "1.0.234", "en": ["Added links."], "zh": ["新增链接。"]}]) + "\n"
            write("mobileapp/ios/GtmuxMobile.xcodeproj/project.pbxproj", "MARKETING_VERSION = 1.0.233;\nCODE_SIGN_STYLE = Manual;\n")
            write("mobileapp/src/version.ts", valid_ver_ts.replace("1.0.234", "1.0.233"))
            write("mobileapp/src/releaseNotes.ts", valid_notes_ts.replace("1.0.234", "1.0.233"))
            write("mobileapp/release-notes/android.json", valid_android.replace("1.0.234", "1.0.233"))
            write("mobileapp/fastlane/metadata/en-US/release_notes.txt", "- Old\n")
            write("mobileapp/fastlane/metadata/zh-Hans/release_notes.txt", "- 旧\n")
            git("add", "."); git("commit", "-m", "base"); base = git("rev-parse", "HEAD")

            write("mobileapp/ios/GtmuxMobile.xcodeproj/project.pbxproj", "MARKETING_VERSION = 1.0.234;\nCODE_SIGN_STYLE = Manual;\n")
            write("mobileapp/src/version.ts", valid_ver_ts)
            write("mobileapp/src/releaseNotes.ts", valid_notes_ts)
            write("mobileapp/release-notes/android.json", valid_android)
            write("mobileapp/fastlane/metadata/en-US/release_notes.txt", "- New\n")
            write("mobileapp/fastlane/metadata/zh-Hans/release_notes.txt", "- 新\n")
            write("mobileapp/release-notes/1.0.234.en.txt", "- New\n")
            write("mobileapp/release-notes/1.0.234.zh.txt", "- 新\n")
            write("mobileapp/release-notes/1.0.234.srchash", "a" * 64 + "\n")
            git("add", "."); git("commit", "-m", "release-prep"); head = git("rev-parse", "HEAD")

            real_run = subprocess.run
            with patch("ci.subprocess.run", wraps=real_run) as run:
                run.side_effect = lambda *args, **kwargs: real_run(*args, cwd=temp, **kwargs)
                paths = ci.changed_files(base, head, "pull_request")
                self.assertTrue(ci.confirmed_release_metadata_only(base, head, "pull_request", paths))
                self.assertTrue(ci.confirmed_release_metadata_only(base, head, "push", paths))
                self.assertEqual(ci.classify(paths, release_metadata_only=True)["selected"], ["mobile"])
                # Default (without proof) stays conservative.
                self.assertIn("android-emulator", ci.classify(paths)["selected"])
                self.assertIn("ios-native", ci.classify(paths)["selected"])

                # Product file alongside release metadata fails closed.
                self.assertFalse(ci.confirmed_release_metadata_only(base, head, "pull_request", paths + ["mobileapp/src/ui/ChatView.tsx"]))
                # Pure docs without release metadata returns False (docs already select []).
                self.assertFalse(ci.confirmed_release_metadata_only(base, head, "pull_request", ["README.md"]))
                # Invalid refs fail closed.
                self.assertFalse(ci.confirmed_release_metadata_only("bad", head, "pull_request", paths))

                # Non-MARKETING_VERSION change in project.pbxproj fails closed.
                write("mobileapp/ios/GtmuxMobile.xcodeproj/project.pbxproj", "MARKETING_VERSION = 1.0.234;\nCODE_SIGN_STYLE = Automatic;\n")
                git("add", "."); git("commit", "-m", "pbx-edit"); pbx_head = git("rev-parse", "HEAD")
                self.assertFalse(ci.confirmed_release_metadata_only(base, pbx_head, "push", ci.changed_files(base, pbx_head, "push")))

                # Executable code injected into version.ts fails closed.
                git("reset", "--hard", head)
                write("mobileapp/src/version.ts", valid_ver_ts + "console.log('extra');\n")
                git("add", "."); git("commit", "-m", "ver-edit"); ver_head = git("rev-parse", "HEAD")
                self.assertFalse(ci.confirmed_release_metadata_only(base, ver_head, "push", ci.changed_files(base, ver_head, "push")))

                # Executable code injected into releaseNotes.ts fails closed.
                git("reset", "--hard", head)
                write("mobileapp/src/releaseNotes.ts", valid_notes_ts + "export const X = 1;\n")
                git("add", "."); git("commit", "-m", "notes-edit"); notes_head = git("rev-parse", "HEAD")
                self.assertFalse(ci.confirmed_release_metadata_only(base, notes_head, "push", ci.changed_files(base, notes_head, "push")))

                # Malformed android.json or srchash fails closed.
                git("reset", "--hard", head)
                write("mobileapp/release-notes/android.json", '{"bad": true}\n')
                git("add", "."); git("commit", "-m", "android-bad"); bad_a = git("rev-parse", "HEAD")
                self.assertFalse(ci.confirmed_release_metadata_only(base, bad_a, "push", ci.changed_files(base, bad_a, "push")))

                git("reset", "--hard", head)
                write("mobileapp/release-notes/1.0.234.srchash", "not-a-sha256\n")
                git("add", "."); git("commit", "-m", "hash-bad"); bad_h = git("rev-parse", "HEAD")
                self.assertFalse(ci.confirmed_release_metadata_only(base, bad_h, "push", ci.changed_files(base, bad_h, "push")))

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
        self.assertIn("runs-on: xcode-27", block)
        self.assertIn("DEVELOPER_DIR: /Applications/Xcode_27.3.app/Contents/Developer", block)
        self.assertNotIn("macos-15-intel", block)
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
        self.assertIn("runs-on: xcode-27", block)
        self.assertIn("DEVELOPER_DIR: /Applications/Xcode_27.3.app/Contents/Developer", block)
        self.assertIn('test "$(uname -m)" = arm64', block)
        self.assertNotIn("swift build -c release", block)
        self.assertIn("GTMUX_UNIVERSAL: '1'", block)
        self.assertIn("bash macapp/build.sh", block)
        self.assertIn("lipo -archs", block)
        self.assertIn("swift test --package-path shared/UsageWidgets", block)
        self.assertIn("swift test --parallel --num-workers 1", block)
        self.assertIn("./scripts/check-design.sh", block)
        # Retries must keep the qualified ARM host.
        ios = workflow.split("  ios-native:\n", 1)[1].split("\n  relay-worker:", 1)[0]
        self.assertIn("runs-on: xcode-27", ios)

    def test_ios_delivery_and_store_assets_pin_arm_toolchain_and_sha_actions(self):
        root = Path(__file__).resolve().parents[1]
        text = (root / ".github/workflows/ios-test-delivery.yml").read_text()
        block = text.split("  delivery:\n", 1)[1]
        self.assertIn("runs-on: xcode-27\n", block)
        self.assertIn("DEVELOPER_DIR: /Applications/Xcode_27.3.app/Contents/Developer", block)
        self.assertIn('test "$(uname -m)" = arm64', block)
        self.assertIn("environment: ios-test-delivery", block)
        self.assertIn("hosted-signing.rb", block)
        self.assertIn("CODE_SIGN_IDENTITY='Apple Distribution'", block)
        self.assertNotIn("continue-on-error:", block)

        store = (root / ".github/workflows/ios-store-assets.yml").read_text()
        self.assertNotIn("macos-latest", store)
        self.assertIn("runs-on: xcode-27\n", store)
        self.assertIn("DEVELOPER_DIR: /Applications/Xcode_27.3.app/Contents/Developer", store)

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

    def test_ARP_003_release_and_ios_workflow_speedup_contracts(self):
        root = Path(__file__).resolve().parents[1]
        rel_wf = (root / ".github/workflows/release.yml").read_text()
        source_block = rel_wf.split("  source:\n", 1)[1].split("  goreleaser:\n", 1)[0]
        goreleaser_block = rel_wf.split("  goreleaser:\n", 1)[1].split("  app:\n", 1)[0]
        self.assertIn("go_gate: ${{ steps.resolve.outputs.go_gate }}", source_block)
        self.assertIn("fetch-depth: 0", source_block)
        self.assertIn("if: needs.source.outputs.go_gate == 'fast'", goreleaser_block)
        self.assertIn("make fmt vet lint publisher-test ci-test test-design design-check", goreleaser_block)
        self.assertIn("if: needs.source.outputs.go_gate != 'fast'", goreleaser_block)
        self.assertIn("python3 scripts/check_go_security.py && make check", goreleaser_block)

        ci_ios = (root / ".github/workflows/ci.yml").read_text().split("  ios-native:\n", 1)[1].split("  relay-worker:\n", 1)[0]
        self.assertIn("path: ~/Library/Caches/CocoaPods", ci_ios)
        self.assertIn("hashFiles('mobileapp/ios/Podfile.lock')", ci_ios)
        self.assertNotIn("restore-keys:", ci_ios)
        self.assertNotIn("DerivedData", ci_ios)
        self.assertIn('if [ "$XCODE_JOBS" -gt 4 ]; then XCODE_JOBS=4; fi', ci_ios)
        self.assertIn('-jobs "$XCODE_JOBS"', ci_ios)

    def test_CIH_001_web_shared_generators_and_workflow_hardening(self):
        root = Path(__file__).resolve().parents[1]
        # promptIdentity.js and every mobileapp/src input read by gen-*-web.cjs must select web.
        expected = ci.ANDROID_JOBS | {"mobile", "web", "ios-native"}
        self.assertEqual(set(ci.classify(["mobileapp/src/screens/promptIdentity.js"])["selected"]), expected)

        discovered = {"mobileapp/src/screens/promptIdentity.js"}
        for gen in sorted((root / "mobileapp/scripts").glob("gen-*-web.cjs")):
            body = gen.read_text(encoding="utf-8")
            for match in re.findall(r"mobileapp/src/[A-Za-z0-9_./-]+\.(?:tsx|json|cjs|ts|js)\b", body):
                discovered.add(match)
            if gen.name == "gen-reading-web.cjs":
                for name in re.findall(r"\['([A-Za-z0-9_]+)','Gtmux", body):
                    discovered.add(f"mobileapp/src/ui/{name}.ts")
        shared_trace = json.loads((root / "mobileapp/src/trace/shared-sources.json").read_text(encoding="utf-8"))
        discovered.update(shared_trace.values())
        self.assertGreaterEqual(len(discovered), 9)
        for path in sorted(discovered):
            with self.subTest(web_shared_input=path):
                self.assertIn("web", ci.classify([path])["selected"])

        # OS-sensitive Linux jobs in ci.yml must pin ubuntu-24.04.
        ci_wf = (root / ".github/workflows/ci.yml").read_text(encoding="utf-8")
        jobs_section = ci_wf.split("jobs:\n", 1)[1]
        for job_name in ("test", "android-native", "android-phone-shards", "android-emulator-shards", "web"):
            block = re.split(r"\n  \S", jobs_section.split(f"  {job_name}:\n", 1)[1], maxsplit=1)[0]
            with self.subTest(ci_job=job_name):
                self.assertIn("runs-on: ubuntu-24.04\n", block)

        # android-test-delivery.yml pins ubuntu-24.04, installs build-tools;36.0.0, and uses aapt2 badging.
        android_del = (root / ".github/workflows/android-test-delivery.yml").read_text(encoding="utf-8")
        self.assertNotIn("runs-on: ubuntu-latest", android_del)
        self.assertGreaterEqual(android_del.count("runs-on: ubuntu-24.04"), 2)
        self.assertIn("packages: platform-tools build-tools;36.0.0", android_del)
        self.assertIn("tools/'aapt2','dump','badging'", android_del)
        self.assertNotIn("tools/'aapt','dump','badging'", android_del)

        # release.yml cask publish must not enable xtrace near HOMEBREW_TAP_TOKEN and must use sha256sum.
        rel_wf = (root / ".github/workflows/release.yml").read_text(encoding="utf-8")
        cask_block = rel_wf.split("publish Gtmux.app cask to the tap", 1)[1].split("  mirror:\n", 1)[0]
        self.assertIn("set -euo pipefail", cask_block)
        self.assertNotIn("set -euxo", cask_block)
        self.assertIn('sha256sum "$ZIP"', cask_block)
        self.assertNotIn("shasum -a 256", cask_block)

    def test_XMF_001_resolve_xcode_minor_fallback_and_workflow_wiring(self):
        root = Path(__file__).resolve().parents[1]
        resolver = root / "scripts/resolve-xcode.sh"
        self.assertTrue(resolver.is_file())

        with tempfile.TemporaryDirectory() as tmp:
            apps = Path(tmp) / "Applications"
            env_file = Path(tmp) / "github_env"
            # 1. Exact pinned path wins without emitting a warning.
            exact = apps / "Xcode_27.3.app/Contents/Developer"
            exact.mkdir(parents=True)
            env_file.write_text("", encoding="utf-8")
            env = {
                **os.environ,
                "GTMUX_XCODE_APPS_DIR": str(apps),
                "GTMUX_SKIP_XCODEBUILD": "1",
                "DEVELOPER_DIR": str(exact),
                "GITHUB_ENV": str(env_file),
            }
            res = subprocess.run(["bash", str(resolver)], env=env, capture_output=True, text=True)
            self.assertEqual(res.returncode, 0, res.stderr)
            self.assertNotIn("::warning::", res.stdout)
            self.assertIn(f"DEVELOPER_DIR={exact}\n", env_file.read_text(encoding="utf-8"))

            # Workflows must check the compiler itself even when the path exists.
            probe = 'xcodebuild() { printf "%s\\n" "$FAKE_VERSION"; }; source "$RESOLVER"'
            for version, valid in (("Xcode 27.3\nBuild version 27C47", True),
                                   ("Xcode 27.3\nBuild version 27C46", False),
                                   ("Xcode 27.1\nBuild version 27C47", False),
                                   ("", False)):
                with self.subTest(version=version):
                    result = subprocess.run(["bash", "-c", probe],
                                            env=dict(env, RESOLVER=str(resolver), FAKE_VERSION=version),
                                            capture_output=True, text=True)
                    self.assertEqual(result.returncode == 0, valid, result.stderr)
                    self.assertIn(version, result.stdout)

            # 2. Missing exact path falls back to newest matching point release with ::warning::.
            shutil.rmtree(apps / "Xcode_27.3.app")
            p1 = apps / "Xcode_27.3.1.app/Contents/Developer"
            p2 = apps / "Xcode_27.3.2.app/Contents/Developer"
            other = apps / "Xcode_26.5.9.app/Contents/Developer"
            for d in (p1, p2, other):
                d.mkdir(parents=True)
            env_file.write_text("", encoding="utf-8")
            res = subprocess.run(["bash", str(resolver)], env=env, capture_output=True, text=True)
            self.assertEqual(res.returncode, 0, res.stderr)
            self.assertIn("::warning::", res.stdout)
            self.assertIn("Xcode_27.3.2.app/Contents/Developer", res.stdout)
            self.assertIn(f"DEVELOPER_DIR={p2}\n", env_file.read_text(encoding="utf-8"))

            # 3. Missing minor version fails closed.
            shutil.rmtree(apps / "Xcode_27.3.1.app")
            shutil.rmtree(apps / "Xcode_27.3.2.app")
            res = subprocess.run(["bash", str(resolver)], env=env, capture_output=True, text=True)
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("no Xcode matching 27.3.x found", res.stderr)

        # 4. All macOS/iOS workflow jobs wire resolve-xcode.sh alongside pinned DEVELOPER_DIR.
        for wf_name, needle in (
            (".github/workflows/ci.yml", "source scripts/resolve-xcode.sh"),
            (".github/workflows/release.yml", "source ../workflow/scripts/resolve-xcode.sh"),
            (".github/workflows/ios-test-delivery.yml", "source workflow/scripts/resolve-xcode.sh"),
            (".github/workflows/ios-store-assets.yml", "source scripts/resolve-xcode.sh"),
        ):
            body = (root / wf_name).read_text(encoding="utf-8")
            with self.subTest(workflow=wf_name):
                expected = {"ci.yml": 2, "ios-store-assets.yml": 3}.get(Path(wf_name).name, 1)
                self.assertEqual(body.count("runs-on: xcode-27"), expected)
                self.assertEqual(body.count("DEVELOPER_DIR: /Applications/Xcode_27.3.app/Contents/Developer"), expected)
                self.assertEqual(body.count(needle), expected)


class CapacityTests(unittest.TestCase):
    def setUp(self):
        self.run_data = dict(id=8, workflow_id=9, event="push", head_branch="main", head_sha="a" * 40,
                             path=".github/workflows/ci.yml", head_repository={"full_name": "org/project"},
                             status="completed", conclusion="failure", run_attempt=1)
        self.job = dict(id=12, run_id=8, run_attempt=1, status="completed", conclusion="cancelled",
                        name="iOS app and extensions compile (unsigned)", runner_id=0, steps=[], labels=["xcode-27"])
        self.summary = dict(self.job, id=13, name="ci-required", conclusion="failure", labels=["ubuntu-latest"])
        self.notes = [dict(annotation_level="failure", message=ci_recovery.CAPACITY)]
        self.jobs = [self.job, self.summary]
        self.writes = []

    def simulate(self, *, sha=None, live=None, latest=8, total=None):
        self.writes.clear()
        tip = sha or self.run_data["head_sha"]

        def api(path, method="GET"):
            if method == "POST":
                self.writes.append(path)
            elif path == "actions/runs/8/jobs?filter=latest&per_page=100":
                return dict(jobs=self.jobs, total_count=total or len(self.jobs))
            elif path.startswith("check-runs/"):
                return self.notes
            elif path == "git/ref/heads/main":
                return {"object": {"sha": tip}}
            elif path.startswith("pulls?"):
                return [{"head": dict(repo={"full_name": "org/project"}, sha=tip, ref="topic")}]
            elif path.startswith("actions/workflows/ci.yml/runs?"):
                return {"workflow_runs": [{"id": latest}]}
            elif path == "actions/runs/8":
                return live or self.run_data
            else:
                self.fail(path)

        ci_recovery.recover(self.run_data, "org/project", api)
        return list(self.writes)

    def test_CIRX_001_retry_only_current_unallocated_jobs(self):
        expected = ["actions/runs/8/rerun-failed-jobs"]
        self.assertEqual(self.simulate(), expected)
        self.jobs.append(dict(self.job, id=14, name="menu-bar app build (macOS)", labels=["xcode-27"]))
        self.assertEqual(self.simulate(), expected)
        self.assertFalse(self.simulate(sha="b" * 40))
        self.assertFalse(self.simulate(total=101))
        self.assertFalse(self.simulate(latest=10))
        self.assertFalse(self.simulate(live=dict(self.run_data, run_attempt=2)))
        self.run_data.update(event="pull_request", head_branch="topic")
        self.assertEqual(self.simulate(), expected)
        self.assertFalse(self.simulate(sha="b" * 40))
        self.run_data["head_repository"] = {"full_name": "other/project"}
        self.assertFalse(self.simulate())

    def test_CIRX_001_no_operator_or_code_retries(self):
        for change in [dict(runner_id=1), dict(steps=[{}]), dict(status="in_progress"),
                       dict(labels=["ubuntu-latest"]), dict(conclusion="failure"), dict(run_attempt=2)]:
            with self.subTest(change=change):
                self.jobs = [self.summary, dict(self.job, **change)]
                self.assertFalse(self.simulate())
        self.jobs = [self.summary, self.job, dict(self.summary, name="test")]
        self.assertFalse(self.simulate())
        self.jobs.pop()
        for reason in ("billing", "superseded", "cancelled by user"):
            self.notes[0]["message"] = reason
            self.assertFalse(self.simulate())
        self.notes[0]["message"] = ci_recovery.CAPACITY
        self.job["labels"] = ["macos-15-intel"]
        self.assertFalse(self.simulate())
        self.job["labels"] = ["xcode-27"]
        for attempt in (2, 3):
            self.job["run_attempt"] = self.summary["run_attempt"] = self.run_data["run_attempt"] = attempt
            self.assertEqual(bool(self.simulate()), attempt == 2)

    def test_CIRX_002_native_impact(self):
        android = ci.ANDROID_JOBS | {"mobile"}
        apple = "mobileapp/ios/GtmuxWidget/Info.plist"
        self.assertEqual(set(ci.classify([apple])["selected"]), {"ios-native", "mobile"})
        for path in ("mobileapp/android/app/src/main/java/com/app/Main.kt",
                     "mobileapp/android/app/src/test/java/Test.java", "mobileapp/e2e/android/run.cjs"):
            self.assertEqual(set(ci.classify([path])["selected"]), android)
            self.assertEqual(set(ci.classify([path, apple])["selected"]), android | {"ios-native"})
            for other in ("mobileapp/android/build.gradle", "mobileapp/ios/Podfile", "unknown"):
                self.assertTrue(ci.classify([path, other])["full"])

    def test_CIRX_003_recovery_and_cache_boundaries(self):
        listener = (ROOT / ".github/workflows/ci-recovery.yml").read_text()
        self.assertIn("ref: ${{ github.sha }}", listener)
        self.assertIn("python3 -I scripts/ci_recovery.py", listener)
        for unsafe in ("workflow_run.head_sha", "secrets.", "download-artifact", "pull_request_target"):
            self.assertNotIn(unsafe, listener)
        workflow = (ROOT / ".github/workflows/ci.yml").read_text()
        self.assertIn("go.mod\n            go.sum", workflow)
        self.assertIn("--build-cache", workflow)
        self.assertIn("hashFiles('tests/web/package-lock.json')", workflow)
        self.assertIn("npx playwright install --only-shell chromium", workflow)
        self.assertNotIn("actions: write", workflow)

    def test_SRCI_003_browser_setup(self):
        workflow = (ROOT / ".github/workflows/ci.yml").read_text()
        web = workflow.split("\n  web:\n", 1)[1].split("\n  ios-native:", 1)[0]
        setup, rendered = web.split("- name: Rendered desktop", 1)
        self.assertIn("timeout-minutes: 20", rendered)
        self.assertIn("node --test --test-concurrency=2 --test-reporter=tap *.test.cjs", rendered)
        sh = setup.split("- name: Browser dependencies", 1)[1].split("run: |", 1)[1]
        self.assertIn("chromium.launch()", sh)
        for status in (0, 1):
            mock = ("npm() { :; }\nnpx() { echo \"$@\"; }\nnode() { return " + str(status) + "; }\n")
            result = subprocess.check_output(["bash", "-ec", mock + sh], text=True)
            expected = ["playwright install --only-shell chromium"]
            if status:
                expected.append("playwright install-deps chromium")
            self.assertEqual(result.splitlines(), expected)



class StoreCaptureTests(unittest.TestCase):
    def test_SCSCOPE_001_isolated_store_scripts(self):
        def plan(raw, proof=True):
            modified = set()
            paths = ci.parse_diff(raw.encode(), modified)
            return ci.classify(paths, unit_test_isolation=proof, modified=modified)

        for path, stage in ci.STORE_CAPTURES.items():
            edit = f"M\0{path}\0"
            result = plan(edit + "M\0docs/test/implementations.json\0")
            self.assertEqual(result["selected"], ["mobile"])
            self.assertIn(stage, result["reasons"][0])
            self.assertIn("ios-native", plan(edit, False)["selected"])
            for raw in (f"D\0{path}\0", f"A\0{path}\0", f"R100\0{path}\0docs/old.md\0",
                        edit + "M\0mobileapp/e2e/driver.ts\0", edit + "M\0mobileapp/src/ui/Composer.tsx\0",
                        edit + "M\0mobileapp/package.json\0", edit + "M\0unknown\0"):
                self.assertTrue(ci.ANDROID_JOBS.issubset(plan(raw)["selected"]))
                self.assertIn("ios-native", plan(raw)["selected"])
            self.assertTrue(ci.classify([path], "forced", True, modified={path})["full"])

    def test_SCSCOPE_002_verify_only(self):
        flow = (ROOT / ".github/workflows/ios-store-assets.yml").read_text()
        source, rest = flow.split("\n  build:")
        build, rest = rest.split("\n  capture:")
        capture, render = rest.split("\n  render:")
        self.assertIn('^(render-only|verify-phone|verify-ipad)$ && -n "$REUSE"', source)
        self.assertIn("if: inputs.stage == 'capture'", build)
        self.assertNotIn("$STAGE", build)
        self.assertIn("needs.build.result == 'skipped'", capture)
        self.assertIn('--run "$REUSE" --kind simulator\n', capture)
        self.assertIn('if [[ "$STAGE" == capture && -n "$REUSE" ]]', capture)
        self.assertIn('--slot "${STAGE#verify-}"', capture)
        self.assertIn("inputs.stage == 'capture' && 'store-checkpoint' || 'store-verification'", capture)
        self.assertIn("inputs.stage == 'capture' && needs.capture.result == 'success'", render)


class AndroidImageTests(unittest.TestCase):
    def test_AJR_001_retry_only_a_broken_android_image(self):
        action = ROOT / '.github/actions/android-emulator'
        workflow = (action / 'action.yml').read_text()
        with tempfile.TemporaryDirectory() as directory:
            sdk = Path(directory) / 'sdkmanager'
            sdk.write_text("""#!/bin/bash
echo "$*" >> calls
if [[ "$MODE" == ok ]]; then exit 0; fi
if [[ "$MODE" == license ]]; then echo "License not accepted" >&2; exit 7; fi
if [[ $(wc -l < calls) -eq 2 ]]; then
    if [[ "$MODE" == recover ]]; then exit 0; fi
    exit 9
fi
echo "Warning: Error on ZipFile unknown archive" >&2
exit 1
""")
            sdk.chmod(0o700)
            calls = Path(directory) / 'calls'
            for mode, code, count in [('ok', 0, 1), ('recover', 0, 2), ('broken', 9, 2), ('license', 7, 1)]:
                with self.subTest(mode=mode):
                    calls.write_text('')
                    env = dict(os.environ, MODE=mode, PATH=directory + os.pathsep + os.environ['PATH'])
                    result = subprocess.run(['bash', action / 'prepare-image.sh'], cwd=directory,
                                            env=env, text=True, capture_output=True, timeout=5)
                    self.assertEqual(result.returncode, code, result.stderr)
                    image = ';'.join(re.search(rf'^ +{key}: (\S+)$', workflow, re.M)[1]
                                     for key in ('api-level', 'target', 'arch'))
                    self.assertEqual(calls.read_text().splitlines(),
                                     [f'--install system-images;android-{image} --channel=0'] * count)
        self.assertLess(workflow.index('prepare-image.sh'), workflow.index('reactivecircus/android-emulator-runner@'))
        self.assertEqual(workflow.count('device_journeys.py android '), 1)


if __name__ == "__main__":
    unittest.main()
