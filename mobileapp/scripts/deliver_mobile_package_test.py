import hashlib
import importlib.util
import json
import os
from pathlib import Path
import plistlib
import subprocess
import tempfile
import unittest

from delivery_source import DeliveryError

spec = importlib.util.spec_from_file_location(
    "deliver_mobile_package", Path(__file__).with_name("deliver-mobile-package.py")
)
handoff = importlib.util.module_from_spec(spec)
spec.loader.exec_module(handoff)

NOW = 1_800_000_000
SAMPLE_URL = "https://builds.ccy.dev/install/b89ba4fa44f488e56a22da860ae835111b1f84eaf6e3db41872a6fd74e973850"


def write_private(path: Path, data: bytes) -> str:
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    path.write_bytes(data)
    os.chmod(path, 0o600)
    return hashlib.sha256(data).hexdigest()


def make_publication(sha: str, size: int, *, version="1.0.208", build="72.1", expires=NOW + 86400, url=SAMPLE_URL):
    return {
        "build": {
            "platform": "ios",
            "id": "b00f0591-2d1e-438f-a496-6f99e405ccf7",
            "app": "gtmux",
            "bundleId": "com.gtmux.app",
            "version": version,
            "build": build,
            "bytes": size,
            "sha256": sha,
        },
        "installation": {
            "id": "5bd2345c-636e-4366-b0dd-089dbfe7c7b0",
            "expiresAt": expires,
            "url": url,
        },
    }


class DeliverMobilePackageTests(unittest.TestCase):
    def make_work_dir(self) -> tempfile.TemporaryDirectory:
        tmp = tempfile.TemporaryDirectory(prefix="gtmux-handoff-test-")
        os.chmod(tmp.name, 0o700)
        return tmp

    def test_KDH_001_nested_evidence_precedes_install(self):
        with self.make_work_dir() as raw:
            work = Path(raw)
            sha = write_private(work / "gtmux.apk", b"apk")
            verification = work / "VERIFICATION.json"
            for evidence in ([], {}, {"apk": {}}, {"apk": {"sha256": sha, "bytes": 4}},
                             {"apk": {"sha256": "0" * 64, "bytes": 3}}):
                with self.subTest(evidence=evidence):
                    write_private(verification, json.dumps(evidence).encode())
                    with self.assertRaises(DeliveryError):
                        handoff.deliver("android", work, verification=verification,
                                        which=lambda _: self.fail("unexpected device access"))

    def test_KDH_002_publish_retry_preserves_receipt(self):
        with self.make_work_dir() as raw:
            work = Path(raw)
            sha = write_private(work / "gtmux.apk", b"apk")
            verification = work / "VERIFICATION.json"
            write_private(verification, json.dumps({"apk": {"sha256": sha, "bytes": 3}}).encode())
            receipt = work / "receipt.json"
            write_private(receipt, json.dumps({"metadata": {"id": "pending", "sha256": sha}}).encode())

            def publish(cmd, **kwargs):
                self.assertIn("publish", cmd)
                self.assertIn("--receipt", cmd)
                self.assertEqual(cmd[cmd.index("--receipt") + 1], str(receipt.resolve()))
                pub = make_publication(sha, 3)
                pub["build"]["platform"] = "android"
                write_private(Path(cmd[cmd.index("--output") + 1]), json.dumps(pub).encode())
                return subprocess.CompletedProcess(cmd, 0)

            out = handoff.deliver("android", work, verification=verification, link_only=True,
                                  uploader=work / "builds.py", now=NOW, run_cmd=publish)
            self.assertEqual(out["outcome"], "remote_install_link")
            self.assertNotIn("installation_url", out)

    def test_KDH_002_bad_replacement_keeps_publication(self):
        with self.make_work_dir() as raw:
            work = Path(raw)
            sha = write_private(work / "export" / "gtmux.ipa", b"ipa")
            path = work / "publication.json"
            original = json.dumps(make_publication(sha, 3, expires=NOW - 1)).encode()
            write_private(path, original)

            def publish(cmd, **kwargs):
                self.assertIn("link", cmd)
                write_private(Path(cmd[cmd.index("--output") + 1]), json.dumps(candidate).encode())
                return subprocess.CompletedProcess(cmd, 0)

            for candidate in (make_publication("0" * 64, 3), make_publication("", 3),
                              make_publication(sha, 3, expires=NOW)):
                with self.assertRaises(DeliveryError):
                    handoff.deliver("ios", work, link_only=True, uploader=work / "builds.py",
                                    now=NOW, run_cmd=publish)
                self.assertEqual(path.read_bytes(), original)

    def test_MDH_001_ios_wireless_install_succeeds_on_paired_device_and_prunes(self):
        with self.make_work_dir() as raw:
            work = Path(raw)
            ipa_bytes = b"synthetic-signed-ipa"
            sha = write_private(work / "export" / "gtmux.ipa", ipa_bytes)
            write_private(
                work / "publication.json",
                json.dumps(make_publication(sha, len(ipa_bytes))).encode("utf-8"),
            )
            (work / "App.xcarchive").mkdir(mode=0o700)
            write_private(work / "result.tar.gz", b"archive")
            calls = []
            xml_payload = plistlib.dumps([
                {"CFBundleIdentifier": "com.gtmux.app", "CFBundleShortVersionString": "1.0.208"}
            ])

            def fake_run(cmd, **_kwargs):
                calls.append(cmd)
                if cmd == ["idevice_id", "-l"]:
                    return subprocess.CompletedProcess(cmd, 0, stdout="", stderr="")
                if cmd == ["idevice_id", "-n"]:
                    return subprocess.CompletedProcess(cmd, 0, stdout="00008130-001C75142290013A\n", stderr="")
                if cmd[:4] == ["ideviceinstaller", "-u", "00008130-001C75142290013A", "-n"] and cmd[4] == "install":
                    return subprocess.CompletedProcess(cmd, 0, stdout="Complete\n", stderr="")
                if cmd == ["ideviceinstaller", "-u", "00008130-001C75142290013A", "-n", "list", "--xml"]:
                    return subprocess.CompletedProcess(cmd, 0, stdout=xml_payload, stderr=b"")
                raise AssertionError(f"Unexpected command: {cmd}")

            res = handoff.deliver(
                "ios", work, audience="user", prune=True, now=NOW,
                run_cmd=fake_run, which=lambda name: f"/opt/homebrew/bin/{name}",
            )
            self.assertEqual(res["outcome"], "installed_locally")
            self.assertEqual(res["transport"], "wireless")
            self.assertEqual(res["device_id"], "00008130-001C75142290013A")
            self.assertEqual(res["version"], "1.0.208")
            self.assertNotIn("installation_url", res)
            self.assertEqual(set(res["pruned"]), {"App.xcarchive", "result.tar.gz"})
            self.assertFalse((work / "App.xcarchive").exists())
            self.assertTrue((work / "export" / "gtmux.ipa").exists())

    def test_MDH_001_ios_unreachable_returns_remote_url_for_user_and_redacts_receipt(self):
        with self.make_work_dir() as raw:
            work = Path(raw)
            ipa_bytes = b"synthetic-signed-ipa-2"
            sha = write_private(work / "export" / "gtmux.ipa", ipa_bytes)
            write_private(
                work / "publication.json",
                json.dumps(make_publication(sha, len(ipa_bytes))).encode("utf-8"),
            )

            def fake_run(cmd, **_kwargs):
                return subprocess.CompletedProcess(cmd, 0, stdout="", stderr="")

            user_out = handoff.deliver(
                "ios", work, audience="user", now=NOW,
                run_cmd=fake_run, which=lambda name: f"/usr/local/bin/{name}",
            )
            self.assertEqual(user_out["outcome"], "remote_install_link")
            self.assertEqual(user_out["direct_skip_reason"], "no_reachable_device")
            self.assertEqual(user_out["installation_url"], SAMPLE_URL)

            receipt_out = handoff.deliver(
                "ios", work, audience="receipt", now=NOW,
                run_cmd=fake_run, which=lambda name: f"/usr/local/bin/{name}",
            )
            self.assertEqual(receipt_out["outcome"], "remote_install_link")
            self.assertNotIn("installation_url", receipt_out)
            self.assertEqual(receipt_out["installation_url_redacted"], "https://builds.ccy.dev/install/<redacted>")

    def test_MDH_001_android_ignores_emulators_and_uploads_remote_link_when_no_phone_attached(self):
        with self.make_work_dir() as raw:
            work = Path(raw)
            apk_bytes = b"synthetic-signed-apk"
            apk_path = work / "gtmux.apk"
            sha = write_private(apk_path, apk_bytes)
            ver_path = work / "VERIFICATION.json"
            write_private(ver_path, json.dumps({"sha256": sha, "version": "1.0.208"}).encode("utf-8"))
            uploader = work / "builds.py"
            write_private(uploader, b"#!/usr/bin/env python3\n")
            published_cmds = []

            def fake_run(cmd, **_kwargs):
                if cmd == ["adb", "devices"]:
                    return subprocess.CompletedProcess(
                        cmd, 0, stdout="List of devices attached\nemulator-5554\tdevice\n", stderr=""
                    )
                if len(cmd) > 3 and Path(cmd[1]).name == "test-publisher.py":
                    published_cmds.append(cmd)
                    out_idx = cmd.index("--output") + 1
                    pub = make_publication(sha, len(apk_bytes))
                    pub["build"]["platform"] = "android"
                    write_private(Path(cmd[out_idx]), json.dumps(pub).encode("utf-8"))
                    return subprocess.CompletedProcess(cmd, 0, stdout="ok\n", stderr="")
                raise AssertionError(f"Unexpected command: {cmd}")

            out = handoff.deliver(
                "android", work, audience="user", package=apk_path, verification=ver_path,
                uploader=uploader, now=NOW, run_cmd=fake_run, which=lambda _: "/usr/bin/adb",
            )
            self.assertEqual(out["outcome"], "remote_install_link")
            self.assertEqual(out["direct_skip_reason"], "no_reachable_device")
            self.assertEqual(out["installation_url"], SAMPLE_URL)
            self.assertEqual(len(published_cmds), 1)
            self.assertIn("--android-verification", published_cmds[0])

    def test_MDH_001_android_installs_directly_on_physical_serial_and_rejects_emulator_target(self):
        with self.make_work_dir() as raw:
            work = Path(raw)
            apk_bytes = b"synthetic-signed-apk-direct"
            apk_path = work / "gtmux.apk"
            sha = write_private(apk_path, apk_bytes)
            ver_path = work / "VERIFICATION.json"
            write_private(ver_path, json.dumps({"apk_sha256": sha, "version": "1.0.208"}).encode("utf-8"))

            with self.assertRaisesRegex(DeliveryError, "emulator"):
                handoff.deliver("android", work, package=apk_path, verification=ver_path, device="emulator-5554")

            def fake_run(cmd, **_kwargs):
                if cmd == ["adb", "devices"]:
                    return subprocess.CompletedProcess(
                        cmd, 0, stdout="List of devices attached\nemulator-5554\tdevice\nR5CX12345\tdevice\n", stderr=""
                    )
                if cmd == ["adb", "-s", "R5CX12345", "install", "-r", str(apk_path)]:
                    return subprocess.CompletedProcess(cmd, 0, stdout="Success\n", stderr="")
                if cmd == ["adb", "-s", "R5CX12345", "shell", "dumpsys", "package", "com.gtmux.app"]:
                    return subprocess.CompletedProcess(cmd, 0, stdout="  versionName=1.0.208\n", stderr="")
                raise AssertionError(f"Unexpected command: {cmd}")

            res = handoff.deliver(
                "android", work, audience="user", package=apk_path, verification=ver_path,
                now=NOW, run_cmd=fake_run, which=lambda _: "/usr/bin/adb",
            )
            self.assertEqual(res["outcome"], "installed_locally")
            self.assertEqual(res["device_id"], "R5CX12345")
            self.assertEqual(res["version"], "1.0.208")

    def test_MDH_001_expired_publication_relinks_existing_build_and_rejects_wide_dir_or_bad_sha(self):
        with self.make_work_dir() as raw:
            work = Path(raw)
            ipa_bytes = b"synthetic-ipa-expired"
            sha = write_private(work / "export" / "gtmux.ipa", ipa_bytes)
            write_private(
                work / "publication.json",
                json.dumps(make_publication(sha, len(ipa_bytes), expires=NOW - 10)).encode("utf-8"),
            )
            uploader = work / "builds.py"
            write_private(uploader, b"#!/usr/bin/env python3\n")
            relink_cmds = []

            def fake_run(cmd, **_kwargs):
                if cmd[0] == "idevice_id":
                    return subprocess.CompletedProcess(cmd, 0, stdout="", stderr="")
                relink_cmds.append(cmd)
                out_idx = cmd.index("--output") + 1
                write_private(Path(cmd[out_idx]), json.dumps(make_publication(sha, len(ipa_bytes))).encode("utf-8"))
                return subprocess.CompletedProcess(cmd, 0, stdout="ok\n", stderr="")

            out = handoff.deliver(
                "ios", work, audience="user", uploader=uploader, now=NOW,
                run_cmd=fake_run, which=lambda name: f"/usr/local/bin/{name}",
            )
            self.assertEqual(out["outcome"], "remote_install_link")
            self.assertEqual(len(relink_cmds), 1)
            self.assertIn("link", relink_cmds[0])
            self.assertIn("b00f0591-2d1e-438f-a496-6f99e405ccf7", relink_cmds[0])

            write_private(
                work / "publication.json",
                json.dumps(make_publication("0" * 64, len(ipa_bytes))).encode("utf-8"),
            )
            with self.assertRaisesRegex(DeliveryError, "SHA-256"):
                handoff.deliver("ios", work, now=NOW)

            os.chmod(work, 0o755)
            with self.assertRaisesRegex(DeliveryError, "0700"):
                handoff.deliver("ios", work, now=NOW)

    def test_C2MWK_008_ios_text_listing_version_uses_boundary_anchored_match(self):
        def run_with_text(listing: str):
            def fake_run(cmd, **_kwargs):
                if cmd[-2:] == ["list", "--xml"]:
                    return subprocess.CompletedProcess(cmd, 1, stdout=b"", stderr=b"unsupported")
                if cmd[-1] == "-l":
                    return subprocess.CompletedProcess(cmd, 0, stdout=listing, stderr="")
                raise AssertionError(f"Unexpected command: {cmd}")
            return fake_run

        # Exact version surrounded by whitespace/quotes/parens passes.
        self.assertEqual(
            handoff.verify_ios_installed(
                "UDID-1", "usb", "1.0.2",
                run_cmd=run_with_text("com.gtmux.app - gtmux 1.0.2\n"),
            ),
            "1.0.2",
        )
        self.assertEqual(
            handoff.verify_ios_installed(
                "UDID-1", "usb", "1.0.2",
                run_cmd=run_with_text('com.gtmux.app, "1.0.2", "gtmux"\n'),
            ),
            "1.0.2",
        )

        # Substring collisions with extra digits or dotted suffixes must be rejected.
        for colliding in (
            "com.gtmux.app - gtmux 1.0.208\n",
            "com.gtmux.app - gtmux 11.0.2\n",
            "com.gtmux.app - gtmux 1.0.2.1\n",
        ):
            with self.assertRaisesRegex(DeliveryError, "did not confirm expected version 1.0.2"):
                handoff.verify_ios_installed(
                    "UDID-1", "usb", "1.0.2",
                    run_cmd=run_with_text(colliding),
                )


if __name__ == "__main__":
    unittest.main()
