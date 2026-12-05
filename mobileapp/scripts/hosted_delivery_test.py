"""Synthetic trust, profile and recovery tests; no Apple/R2 credentials needed."""
import datetime
import importlib.util
import json
import os
import plistlib
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("delivery", Path(__file__).with_name("hosted-ios-delivery.py"))
delivery = importlib.util.module_from_spec(spec)
spec.loader.exec_module(delivery)


def der_item(tag, value):
    size = len(value)
    if size < 128:
        length = bytes([size])
    else:
        encoded = size.to_bytes((size.bit_length() + 7) // 8, "big")
        length = bytes([128 + len(encoded)]) + encoded
    return bytes([tag]) + length + value


def der_dictionary(fields):
    pairs = []
    for key, value in fields.items():
        if isinstance(value, list):
            encoded = der_item(0x30, b"".join(der_item(0x0C, item.encode()) for item in value))
        else:
            encoded = der_item(0x01, b"\xff" if value else b"\x00") if isinstance(value, bool) else der_item(0x0C, value.encode())
        pairs.append(der_item(0x30, der_item(0x0C, key.encode()) + encoded))
    return der_item(0x70, b"\x02\x01\x01" + der_item(0xB0, b"".join(pairs)))


class HostedDeliveryTests(unittest.TestCase):
    def setUp(self):
        self.now = datetime.datetime(2026, 1, 1, tzinfo=datetime.timezone.utc)
        self.commit = "a" * 40
        self.release = {"tag_name": "v1.2.3", "draft": False, "prerelease": False, "published_at": "2026-01-01T00:00:00Z"}
        self.runs = [{"head_sha": self.commit, "head_branch": "main", "event": "push", "run_number": 1, "run_attempt": 1, "status": "completed", "conclusion": "success"}]

    def profile(self, bundle="com.gtmux.app"):
        return {"UUID": "00000000-0000-0000-0000-000000000001", "TeamIdentifier": ["ABCDEFGHIJ"], "ExpirationDate": self.now + datetime.timedelta(days=1), "ProvisionedDevices": ["synthetic-device"], "Entitlements": {"application-identifier": "ABCDEFGHIJ." + bundle, "com.apple.developer.team-identifier": "ABCDEFGHIJ", "get-task-allow": False, "aps-environment": "production"}}

    def test_published_release_exact_main_ci(self):
        delivery.validate_release("v1.2.3", self.release, self.commit, self.runs)

    def test_ui_preview_needs_green_exact_commit_but_no_release(self):
        delivery.validate_ci(self.commit, self.runs)
        for commit in ("main", "v1.2.3", "shortsha", "a" * 39):
            with self.subTest(commit=commit), self.assertRaises(delivery.DeliveryError):
                delivery.validate_ci(commit, self.runs)

    def test_ui_preview_cannot_bypass_missing_ci(self):
        with self.assertRaises(delivery.DeliveryError):
            delivery.validate_ci(self.commit, [])

    def test_arbitrary_ref_and_unpublished_release_refused(self):
        for tag, release in [("main", self.release), ("v1.2.3; echo bad", self.release), ("v1.2.3", {**self.release, "draft": True}), ("v1.2.3", {**self.release, "prerelease": True}), ("v1.2.3", {**self.release, "tag_name": "v1.2.4"})]:
            with self.subTest(tag=tag, release=release), self.assertRaises(delivery.DeliveryError):
                delivery.validate_release(tag, release, self.commit, self.runs)

    def test_ci_from_other_commit_fork_or_pr_refused(self):
        for field, value in [("head_sha", "b" * 40), ("head_branch", "fix/branch"), ("event", "pull_request"), ("status", "in_progress"), ("conclusion", "failure")]:
            with self.subTest(field=field), self.assertRaises(delivery.DeliveryError):
                delivery.validate_release("v1.2.3", self.release, self.commit, [{**self.runs[0], field: value}])

    def test_latest_failed_rerun_cannot_reuse_old_pass(self):
        newer = {**self.runs[0], "run_attempt": 2, "conclusion": "failure"}
        with self.assertRaises(delivery.DeliveryError):
            delivery.validate_release("v1.2.3", self.release, self.commit, [*self.runs, newer])

    def test_preparation_accepts_only_a_real_annotated_tag_at_green_source(self):
        with tempfile.TemporaryDirectory() as temp:
            def git(*args):
                return subprocess.check_output(['git', '-C', temp, *args], stderr=subprocess.DEVNULL).decode().strip()
            git('init'); git('config', 'user.name', 'Synthetic'); git('config', 'user.email', 'test@example.invalid')
            Path(temp, 'source').write_text('synthetic source')
            git('add', '.'); git('commit', '-m', 'source')
            commit = git('rev-parse', 'HEAD')
            git('tag', '-a', 'v1.2.3', '-m', 'stable annotated tag')
            git('tag', 'v1.2.4')
            runs = [{**self.runs[0], 'head_sha': commit}]
            delivery.validate_tag_build('v1.2.3', commit, runs, temp)
            for tag, source, ci in [('v1.2.4', commit, runs), ('v1.2.3', 'b'*40, runs), ('v1.2.3', commit, [])]:
                with self.subTest(tag=tag, source=source), self.assertRaises(delivery.DeliveryError):
                    delivery.validate_tag_build(tag, source, ci, temp)

    def publication(self, *, release=None, ci=None, run=None, jobs=None, tag=None):
        metadata = {'id': 7, 'head_branch': 'v1.2.3', 'head_sha': self.commit, 'event': 'push',
                    'path': '.github/workflows/release.yml', 'run_number': 3, 'run_attempt': 1,
                    'repository': {'full_name': 'chenchaoyi/gtmux'}}
        job = {'name': 'goreleaser', 'run_id': 7, 'head_sha': self.commit,
               'status': 'completed', 'conclusion': 'success'}
        delivery.validate_publication('v1.2.3', self.commit, release or self.release, ci or self.runs,
                                      run or [metadata], jobs or [job],
                                      tag or {'tag': 'v1.2.3', 'object': {'type': 'commit', 'sha': self.commit}})
        return metadata, job

    def test_upload_rechecks_publication_ci_cli_and_remote_tag(self):
        run, job = self.publication()
        for release in [{**self.release, 'published_at': None}, {**self.release, 'draft': True}]:
            with self.assertRaises(delivery.DeliveryError):
                self.publication(release=release)
        for field, value in [('conclusion', 'failure'), ('status', 'in_progress'), ('head_sha', 'b'*40), ('run_id', 6)]:
            with self.subTest(field=field), self.assertRaises(delivery.DeliveryError):
                self.publication(jobs=[{**job, field: value}])
        for newer in [{**run, 'id': 8, 'run_attempt': 2}, {**run, 'head_sha': 'b'*40}, {**run, 'repository': {'full_name': 'other/repo'}}]:
            with self.assertRaises(delivery.DeliveryError):
                self.publication(run=[run, {**newer, 'run_number': 4}], jobs=[job])
        with self.assertRaises(delivery.DeliveryError):
            self.publication(ci=[*self.runs, {**self.runs[0], 'run_attempt': 2, 'conclusion': 'failure'}])
        with self.assertRaises(delivery.DeliveryError):
            self.publication(tag={'tag': 'v1.2.3', 'object': {'type': 'commit', 'sha': 'b'*40}})

    def test_workflow_moves_release_gate_before_upload_without_moving_protection(self):
        text = (Path(__file__).resolve().parents[2] / '.github/workflows/ios-test-delivery.yml').read_text()
        early, late = text.split('  delivery:\n', 1)
        self.assertIn('mode=tagged-build', early)
        self.assertNotIn('/releases/tags/$TAG', early)
        self.assertIn('environment: ios-test-delivery', late)
        self.assertLess(late.index('Archive and export the Ad Hoc IPA'), late.index('Recheck official release'))
        self.assertLess(late.index('hosted-ios-delivery.py publication'), late.index('Publish with the existing service'))
        self.assertIn("if: inputs.purpose == 'release-test'", late)
        self.assertNotIn('continue-on-error:', late)

    def test_ARP_003_hosted_ios_delivery_caches_read_only_downloads_not_derived_data(self):
        text = (Path(__file__).resolve().parents[2] / '.github/workflows/ios-test-delivery.yml').read_text()
        late = text.split('  delivery:\n', 1)[1]
        self.assertIn('cache: npm', late)
        self.assertIn('cache-dependency-path: source/mobileapp/package-lock.json', late)
        self.assertIn('bundler-cache: true', late)
        self.assertIn('path: ~/Library/Caches/CocoaPods', late)
        self.assertIn("key: cocoapods-${{ runner.os }}-${{ hashFiles('source/mobileapp/ios/Podfile.lock') }}", late)
        self.assertNotIn('restore-keys:', late)
        self.assertNotIn('DerivedData', late)
        self.assertIn('(bundle check || bundle install)', late)
        self.assertIn('if [ "$XCODE_JOBS" -gt 4 ]; then XCODE_JOBS=4; fi', late)
        self.assertIn('-jobs "$XCODE_JOBS"', late)

    def test_fast_archive_waits_read_only_for_cli_without_rebuilding(self):
        run, job = self.publication()
        reads, pauses = [], []
        def api(path):
            reads.append(path)
            if '/release.yml/runs' in path:
                return {'workflow_runs': [{**run, 'status': 'in_progress'}]}
            if '/jobs?' in path:
                return {'jobs': [{**job, 'status': 'completed' if pauses else 'in_progress'}]}
            if '/ci.yml/runs' in path:
                return {'workflow_runs': self.runs}
            if path.startswith('git/ref/'):
                return {'object': {'type': 'tag', 'sha': 'c'*40}}
            if path.startswith('git/tags/'):
                return {'tag': 'v1.2.3', 'object': {'type': 'commit', 'sha': self.commit}}
            if path.startswith('releases/tags/'):
                return self.release
            self.fail('Unexpected API read: ' + path)
        result = delivery.await_publication('v1.2.3', self.commit, api, seconds=20,
                                            clock=lambda: sum(pauses), pause=pauses.append)
        self.assertEqual(result['release_run'], 7)
        self.assertEqual(pauses, [10])
        self.assertFalse(any('dispatch' in path or 'rerun' in path for path in reads))

    def test_pending_and_failed_cli_do_not_publish_or_poll_forever(self):
        run, job = self.publication()
        for status, conclusion in [('in_progress', None), ('completed', 'failure'), ('completed', 'cancelled')]:
            calls = []
            def api(path):
                calls.append(path)
                if '/release.yml/runs' in path:
                    return {'workflow_runs': [{**run, 'status': 'in_progress'}]}
                return {'jobs': [{**job, 'status': status, 'conclusion': conclusion}]}
            with self.subTest(status=status, conclusion=conclusion), self.assertRaises(delivery.DeliveryError):
                delivery.await_publication('v1.2.3', self.commit, api, seconds=0)
            self.assertEqual(len(calls), 2)

    def test_all_three_ad_hoc_profiles_supported(self):
        for bundle in delivery.BUNDLES:
            devices, uuid = delivery.profile_check(self.profile(bundle), bundle, "ABCDEFGHIJ", self.now)
            self.assertEqual(devices, {"synthetic-device"})
            self.assertEqual(uuid, self.profile()["UUID"])

    def test_der_scalars_preserve_boolean_types_and_long_lengths(self):
        fields = {"application-identifier": "ABCDEFGHIJ.com.gtmux.app", "get-task-allow": False, "aps-environment": "production", "long": "x" * 300}
        self.assertEqual(delivery.der_entitlements(der_dictionary(fields)), fields)
        self.assertIs(delivery.der_entitlements(der_dictionary({"get-task-allow": True}))["get-task-allow"], True)
        self.assertEqual(delivery.der_entitlements(der_dictionary({"get-task-allow": "false"}))["get-task-allow"], "false")

    def test_malformed_or_unknown_der_fails_without_echoing_payload(self):
        valid = der_dictionary({"get-task-allow": False})
        pair = der_item(0x30, der_item(0x0C, b"get-task-allow") + der_item(0x01, b"\x00"))
        malformed = [b"", b"[Dict] synthetic-sensitive-payload", valid[:-1], valid + b"\x00",
                     der_item(0x70, b"\x02\x01\x01" + der_item(0xB0, pair + pair)),
                     valid.replace(b"\x01\x01\x00", b"\x01\x01\x01"),
                     valid.replace(b"\x02\x01\x01", b"\x02\x01\x02"),
                     b"\x70\x80" + valid[2:], b"\x70\x81" + valid[1:],
                     b"x" * (1024 * 1024 + 1)]
        for data in malformed:
            with self.subTest(data=data[:12]), self.assertRaises(delivery.DeliveryError) as error:
                delivery.der_entitlements(data)
            self.assertNotIn("synthetic-sensitive-payload", str(error.exception))

    def test_exported_app_groups_require_profile_authorization(self):
        key = "com.apple.security.application-groups"
        fields = {key: ["group.example.usage"]}
        signed = delivery.der_entitlements(der_dictionary(fields))
        self.assertEqual(signed, fields)
        delivery.check_app_groups(signed, fields)
        delivery.check_app_groups({}, {})  # Older release sources have no group.
        for profile in ({}, {key: ["group.other"]}, {key: "group.example.usage"}):
            with self.subTest(profile=profile), self.assertRaises(delivery.DeliveryError):
                delivery.check_app_groups(signed, profile)
        for invalid in ("group.example.usage", [""], ["group.example.usage"] * 2):
            with self.subTest(invalid=invalid), self.assertRaises(delivery.DeliveryError):
                delivery.check_app_groups({key: invalid}, fields)

    def test_export_reads_der_and_rejects_debuggable_signed_extensions(self):
        for unsafe in (None, True, "false", "unapproved-group"):
            with self.subTest(unsafe=unsafe), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                for name in ("logs", "signing", "export"):
                    (root / name).mkdir()
                ipa = root / "export/app.ipa"
                ipa.write_bytes(b"synthetic IPA; extraction is mocked")
                app = root / "verify/Payload/Test.app"
                packages = [app, app / "PlugIns/Widget.appex", app / "PlugIns/Notification.appex"]
                for bundle, package in zip(delivery.BUNDLES, packages):
                    package.mkdir(parents=True)
                    (package / "Info.plist").write_bytes(plistlib.dumps({"CFBundleIdentifier": bundle, "CFBundleShortVersionString": "1.2.3", "CFBundleVersion": "4.1"}))

                def signed_output(command, stdout, stderr):
                    package = Path(command[-1]).parent if command[0] == "security" else Path(command[-1])
                    bundle = plistlib.loads((package / "Info.plist").read_bytes())["CFBundleIdentifier"]
                    if command[0] == "security":
                        profile = self.profile(bundle)
                        if bundle != "com.gtmux.app.notificationservice":
                            profile["Entitlements"]["com.apple.security.application-groups"] = ["group.example.usage"]
                        profile["ExpirationDate"] = datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(days=1)
                        stdout.write(plistlib.dumps(profile))
                    else:
                        fields = {"application-identifier": "ABCDEFGHIJ." + bundle, "get-task-allow": False, "aps-environment": "production"}
                        if bundle != "com.gtmux.app.notificationservice":
                            fields["com.apple.security.application-groups"] = ["group.example.usage"]
                        if unsafe is not None and bundle == "com.gtmux.app.widget":
                            if unsafe == "unapproved-group":
                                fields["com.apple.security.application-groups"] = ["group.unapproved"]
                            else:
                                fields["get-task-allow"] = unsafe
                        stdout.write(der_dictionary(fields) if "--der" in command else b"[Dict] human display")
                    return subprocess.CompletedProcess(command, 0)

                with patch.object(delivery, "run") as run, patch.object(delivery.subprocess, "run", side_effect=signed_output):
                    if unsafe is None:
                        self.assertEqual(delivery.verify_export(root, "1.2.3", "4.1", "ABCDEFGHIJ"), ipa)
                        strict = [call.args[0] for call in run.call_args_list if call.args[0][0] == "codesign"]
                        self.assertCountEqual(strict, [["codesign", "--verify", "--strict", str(package)] for package in packages])
                    else:
                        with self.assertRaisesRegex(delivery.DeliveryError, "signed entitlements|App Groups"):
                            delivery.verify_export(root, "1.2.3", "4.1", "ABCDEFGHIJ")

    def test_wrong_team_bundle_or_expired_profile_rejected(self):
        for change in [{"TeamIdentifier": ["WRONGTEAM1"]}, {"ExpirationDate": self.now}, {"ExpirationDate": None}, {"UUID": "invalid"}]:
            with self.subTest(change=change), self.assertRaises(delivery.DeliveryError):
                delivery.profile_check({**self.profile(), **change}, "com.gtmux.app", "ABCDEFGHIJ", self.now)
        for key, value in [("application-identifier", "ABCDEFGHIJ.other"), ("com.apple.developer.team-identifier", "WRONGTEAM1"), ("get-task-allow", True), ("aps-environment", "development")]:
            profile = self.profile()
            profile["Entitlements"][key] = value
            with self.subTest(key=key), self.assertRaises(delivery.DeliveryError):
                delivery.profile_check(profile, "com.gtmux.app", "ABCDEFGHIJ", self.now)

    def test_store_enterprise_or_empty_device_profiles_rejected(self):
        for changes in [{"ProvisionedDevices": []}, {"ProvisionedDevices": None}, {"ProvisionsAllDevices": True}, {"ProvisionedDevices": [None]}]:
            with self.subTest(changes=changes), self.assertRaises(delivery.DeliveryError):
                delivery.profile_check({**self.profile(), **changes}, "com.gtmux.app", "ABCDEFGHIJ", self.now)

    def test_preflight_missing_fields_has_names_not_values(self):
        with tempfile.TemporaryDirectory() as tmp:
            result = subprocess.run(["python3", str(Path(delivery.__file__)), "preflight", "--root", tmp], capture_output=True, text=True, env={"PATH": os.environ["PATH"], "IOS_CERT_PASSWORD": "synthetic-sensitive-password"})
            self.assertEqual(result.returncode, 1)
            self.assertIn("IOS_CERT_P12", result.stderr)
            self.assertNotIn("synthetic-sensitive-password", result.stdout + result.stderr)

    def test_preflight_requires_dedicated_uploader_key(self):
        with tempfile.TemporaryDirectory() as tmp:
            env = {name: "synthetic" for name in delivery.SIGNING_FIELDS}
            env.update(IOS_TEAM_ID="ABCDEFGHIJ", IOS_RESULT_RECIPIENT="age1" + "a" * 58,
                       IOS_PUBLISHER_READ_TOKEN="synthetic-personal-token")
            with self.assertRaisesRegex(delivery.DeliveryError, "IOS_PUBLISHER_SSH_KEY"):
                delivery.preflight(Path(tmp), env)
            env["IOS_PUBLISHER_SSH_KEY"] = "synthetic-dedicated-key"
            with patch.object(delivery, "run") as run:
                delivery.preflight(Path(tmp), env)
            run.assert_called_once()

    def test_recovery_allowlist_excludes_credentials_profiles_and_symlinks(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            names = ["logs/archive.log", "export/app.ipa", "receipt.json", "publication.json", "publication.log", "signing/keychain-password", "signing/certificate.p12", "signing/profiles.json", "signing/profile.mobileprovision", "export/profile.mobileprovision", "source/secret.py", "recovery.tar.gz", "App.xcarchive/Info.plist", "App.xcarchive/Products/Applications/app.app/executable", "App.xcarchive/dSYMs/app.app.dSYM/Contents/Resources/DWARF/app", "App.xcarchive/Products/Applications/app.app/embedded.mobileprovision"]
            for name in names:
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("synthetic")
            (root / "logs/link.log").symlink_to(root / "signing/keychain-password")
            self.assertEqual({str(p.relative_to(root)) for p in delivery.recovery_files(root)}, {"logs/archive.log", "export/app.ipa", "receipt.json", "publication.json", "publication.log", "App.xcarchive/Info.plist", "App.xcarchive/Products/Applications/app.app/executable", "App.xcarchive/dSYMs/app.app.dSYM/Contents/Resources/DWARF/app"})

    def test_failed_child_output_never_echoed(self):
        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "log"
            with self.assertRaises(delivery.DeliveryError):
                delivery.run(["python3", "-c", "import sys;print('synthetic-private-link');sys.exit(7)"], log)
            self.assertIn("synthetic-private-link", log.read_text())

    def test_sealing_uses_recipient_and_excludes_secret_files(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "logs").mkdir()
            (root / "publication.json").write_text(json.dumps({"installation": "synthetic-private-url"}))
            (root / "signing").mkdir()
            (root / "signing/secret").write_text("secret")
            output = root / "result.age"
            def encrypt(command, log):
                import tarfile
                with tarfile.open(command[-1]) as archive:
                    self.assertEqual(archive.getnames(), ["publication.json"])
                self.assertEqual(command[:3], ["age", "-r", "public-recipient"])
                output.write_text("synthetic-ciphertext")
            with patch.object(delivery, "run", side_effect=encrypt):
                delivery.seal(root, output, "public-recipient")
            self.assertTrue(output.exists())
            self.assertFalse((root / "recovery.tar.gz").exists())


if __name__ == "__main__":
    unittest.main()
