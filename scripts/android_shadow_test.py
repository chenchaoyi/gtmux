"""Private Android shadow comparisons use disposable keys and synthetic CI responses."""

import hashlib
import io
import json
import os
import socket
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import android_shadow as shadow


def archive(entries):
    stream = io.BytesIO()
    with zipfile.ZipFile(stream, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data in entries.items():
            z.writestr(name, data if isinstance(data, bytes) else shadow.canonical(data))
    return stream.getvalue()


class AndroidShadowTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        action = self.root / ".github/actions/android-emulator/action.yml"
        action.parent.mkdir(parents=True)
        action.write_text("  arch: x86_64\n  api-level: 36\n")
        self.key = self.root / "key"
        self.public = self.root / "key.pub"
        self.out = self.root / "private"
        self.ledger = self.root / "ledger"
        self.target = t = shadow.Target("a"*40, 42, 2, "tablet", 2)
        self.inputs = t, self.root, self.out, self.ledger
        repo = {"id": 7, "full_name": shadow.REPO}
        self.run_info = dict(id=t.run, repository=repo, head_repository=repo, run_attempt=2,
                             path=shadow.WORKFLOW, head_sha=t.source, event="push", head_branch="main")
        self.job = dict(name="Android tablet emulator shard 2", id=13, run_id=42, run_attempt=2,
                        head_sha=t.source, status="completed", conclusion="success", runner_id=77,
                        created_at="2027-01-01T00:00:00Z", started_at="2027-01-01T00:00:01Z",
                        completed_at="2027-01-01T00:00:22Z")
        suite = shadow.gate.suite()
        self.names = [f"{i:02d}-case" for i in suite[0]]
        self.selected = suite[1][2]
        self.pkg = dict(source=t.source, run=t.run, attempt=1, bytes=3, sha256=hashlib.sha256(b"apk").hexdigest())
        self.build = {"CI-PACKAGE.json": self.pkg, "app-qa.apk": b"apk"}
        rows = [dict(name=self.names[i-1], group=c["group"], capability=c["capability"],
                     status="passed" if i in self.selected else "not-run", reason="Explicit subset")
                for i, c in suite[0].items()]
        self.files = {"LANE.json": t.lane(),
                      "APK.json": dict(file="app-qa.apk", bytes=3, sha256=self.pkg["sha256"]),
                      "RESULTS.json": dict(results=rows, selection=self.selected, schema=2,
                                           serial="emulator-5554", package="com.gtmux.app.qa",
                                           first_automation_failure=None)}
        self.zips = {1: archive(self.build), 2: archive(self.files)}
        self.rows = [dict(id=i, name=name, expired=False,
                          workflow_run=dict(id=42, head_sha=t.source, head_branch="main",
                                            repository_id=7, head_repository_id=7))
                     for i, name in enumerate(["android-qa-42-1", "android-emulator-coverage-tablet-2-42-2"], 1)]
        self.enterContext(patch.dict(os.environ, ANDROID_SERIAL="emulator-5554"))
        self.enterContext(patch.object(shadow, "api", side_effect=self.api))
        self.enterContext(patch.object(shadow, "inventory", return_value=(suite, self.names)))
        self.device = patch.object(shadow, "emulator", return_value={
            "abi": "arm64-v8a", "api": 36, "profile": "pixel_tablet"})
        self.device.start()
        self.addCleanup(self.device.stop)
        self.probe = patch.object(shadow, "ready")
        self.probe.start()
        self.addCleanup(self.probe.stop)
        self.execute = self.enterContext(patch.object(shadow, "journey", side_effect=self.simulate))
        self.git = self.enterContext(patch.object(subprocess, "check_output",
            side_effect=lambda cmd, **kw: t.source if cmd[1] == "rev-parse" else b""))

    def generate(self, key):
        subprocess.run(["ssh-keygen", "-q", "-t", "ed25519", "-C", "test", "-N", "", "-f", key], check=True)

    def api(self, path, output=None):
        if path == "runs/42":
            return self.run_info
        if path == "runs/42/attempts/2/jobs?per_page=100":
            return {"jobs": [self.job], "total_count": 1}
        if path == "runs/42/artifacts?per_page=100":
            for row in self.rows:
                raw = self.zips[row["id"]]
                row.update(digest="sha256:" + hashlib.sha256(raw).hexdigest(), size_in_bytes=len(raw))
            return {"artifacts": self.rows, "total_count": len(self.rows)}
        self.assertIn(path, ["artifacts/1/zip", "artifacts/2/zip"])
        output.write_bytes(self.zips[int(path.split("/")[1])])

    def simulate(self, checkout, folder, apk, selection):
        self.assertEqual(selection, self.selected)
        assignment, = self.ledger.iterdir()
        self.assertEqual(json.loads(assignment.read_text())["lane"], self.target.lane())
        self.assertEqual(json.loads((folder / "LANE.json").read_text()), self.target.lane())
        self.assertEqual(apk.read_bytes(), b"apk")
        for name in ("APK.json", "RESULTS.json"):
            shadow.store(folder / name, self.files[name])
        for i in selection:
            (folder / (self.names[i-1] + ".png")).write_bytes(b"screenshot")

    def start(self):
        self.generate(self.key)
        result = shadow.run(*self.inputs, self.key)
        self.assertEqual(result["status"], "signed")
        self.execute.assert_called_once()

    def compare(self):
        return shadow.compare(*self.inputs, self.public)

    def test_only_clean_pinned_main_runs(self):
        for key, bad in dict(event="pull_request", head_branch="topic", id=12, head_sha="b"*40,
                             run_attempt=1, path="other", head_repository={"full_name": "fork/project"}).items():
            with self.subTest(key=key), patch.dict(self.run_info, {key: bad}), self.assertRaises(ValueError):
                shadow.run(*self.inputs, self.key)
        for state in (["b"*40], [self.target.source, b"modified"]):
            self.git.side_effect = state
            with self.assertRaises(ValueError):
                shadow.run(*self.inputs, self.key)
        self.execute.assert_not_called()

    def test_artifact_provenance_and_bounds(self):
        row = shadow.package_row(self.target, 7)
        for bad in (dict(expired=True), dict(workflow_run={**self.rows[0]["workflow_run"], "id": 9})):
            with patch.dict(self.rows[0], bad), self.assertRaises(ValueError):
                shadow.package_row(self.target, 7)
        self.rows.append(self.rows[0])
        with self.assertRaises(ValueError):
            shadow.package_row(self.target, 7)
        self.rows.pop()
        with self.assertRaises(ValueError):
            shadow.unpack(dict(row, size_in_bytes=300*shadow.MB), self.root, shadow.BUILD)
        cache = self.root / "qa.zip"
        cache.write_bytes(b"wrong")
        with self.assertRaisesRegex(ValueError, "digest"):
            shadow.unpack(row, self.root, shadow.BUILD, cache)
        for name in ("../outside", "unexpected"):
            self.zips[1] = archive({**self.build, name: b"x"})
            with self.assertRaisesRegex(ValueError, "members"):
                shadow.unpack(shadow.package_row(self.target, 7), self.root, shadow.BUILD,
                              self.cached())
        self.zips[1] = archive({**self.build, "app-qa.apk": b"bad"})
        with self.assertRaisesRegex(ValueError, "bytes"):
            shadow.run(*self.inputs, self.key)
        self.execute.assert_not_called()

    def cached(self):
        path = self.root / "qa.zip"
        path.write_bytes(self.zips[1])
        return path

    def test_loopback_must_reach_our_own_server_before_assignment(self):
        self.probe.stop()

        def local_nc(args, **kw):
            self.assertEqual(args[1:3], ["-s", "emulator-5554"])
            with socket.create_connection(("127.0.0.1", int(args[-1])), timeout=2) as client:
                client.sendall(kw["input"])
                response = client.makefile("rb").read()
            if mode == "timeout":
                raise subprocess.TimeoutExpired("adb", 6)
            return subprocess.CompletedProcess(args, 0, stdout=response if mode == "valid" else b"HTTP/1.1 200 OK\r\n\r\nforeign")

        for mode in ("valid", "timeout", "foreign"):
            with self.subTest(mode=mode), patch.object(subprocess, "run", side_effect=local_nc):
                self.assertEqual(shadow.loopback("emulator-5554"), mode == "valid")
        with patch.object(shadow, "loopback", side_effect=[False, True]) as probe:
            shadow.ready("emulator-5554")
            self.assertEqual(probe.call_count, 2)
        with patch.object(shadow, "loopback", return_value=False) as probe:
            with self.assertRaisesRegex(ValueError, "10.0.2.2"):
                shadow.run(*self.inputs, self.key)
            self.assertEqual(probe.call_count, 4)
            self.execute.assert_not_called()
            self.assertFalse(self.ledger.exists())
            self.assertFalse((self.out / "receipt.sig").exists())

    def test_ephemeral_emulator_profile_api_and_path(self):
        self.device.stop()
        avd = self.root / "gtmux-qa-test.avd"
        avd.mkdir()
        (avd / "config.ini").write_text("hw.device.name=pixel_tablet\n")
        values = ["gtmux-qa-test\nOK", str(avd), "arm64-v8a", "36", "1"]
        with patch.dict(os.environ, ANDROID_AVD_HOME=str(self.root)):
            self.git.side_effect = values
            self.assertEqual(shadow.emulator("emulator-5554", "tablet")["api"], 36)
            for i, bad in enumerate(["personal", "/other", "x86", "35", "0"]):
                args = values.copy()
                args[i] = bad
                self.git.side_effect = args
                with self.assertRaises(ValueError):
                    shadow.emulator("emulator-5554", "tablet")
            self.git.side_effect = values
            with self.assertRaises(ValueError):
                shadow.emulator("emulator-5554", "phone")

    def test_never_sign_partial_or_preexisting_results(self):
        self.out.mkdir()
        with self.assertRaises(FileExistsError):
            shadow.run(*self.inputs, self.key)
        self.execute.assert_not_called()
        self.out.rmdir()
        self.execute.side_effect = subprocess.CalledProcessError(1, "journey")
        with self.assertRaises(subprocess.CalledProcessError):
            shadow.run(*self.inputs, self.key)
        self.assertFalse((self.out / "receipt.sig").exists())
        for error in ("case", "missing", "device"):
            with self.subTest(error=error), tempfile.TemporaryDirectory() as tmp:
                base = Path(tmp)
                self.ledger = base / "ledger"

                def incomplete(*args):
                    self.simulate(*args)
                    path = args[1] / "RESULTS.json"
                    result = json.loads(path.read_text())
                    if error == "case":
                        result["results"][-1]["status"] = "failed"
                    elif error == "device":
                        result["serial"] = "emulator-9999"
                    else:
                        next(args[1].glob("*.png")).unlink()
                    path.write_text(json.dumps(result))

                self.execute.side_effect = incomplete
                with self.assertRaises(ValueError):
                    shadow.run(self.target, self.root, base / "out", self.ledger, self.key)
                self.assertFalse((base / "out/receipt.sig").exists())

    def test_signature_challenge_and_single_use(self):
        self.start()
        self.generate(self.root / "other")
        with self.assertRaises(subprocess.CalledProcessError):
            shadow.compare(*self.inputs, self.root / "other.pub")
        path = self.out / "receipt.json"
        signed = path.read_bytes()
        path.write_bytes(signed.replace(b"arm64-v8a", b"x86_64"))
        with self.assertRaises(subprocess.CalledProcessError):
            self.compare()
        path.write_bytes(signed)
        challenge, = self.ledger.iterdir()
        original = challenge.read_bytes()
        challenge.write_bytes(b"{}")
        with self.assertRaisesRegex(ValueError, "challenge"):
            self.compare()
        challenge.write_bytes(original)
        with patch("time.time", return_value=json.loads(original)["created"] + shadow.TTL + 1):
            with self.assertRaisesRegex(ValueError, "Expired"):
                self.compare()
        image = next((self.out / "evidence").glob("*.png"))
        image.write_bytes(b"changed")
        with self.assertRaisesRegex(ValueError, "signed"):
            self.compare()
        image.write_bytes(b"screenshot")
        self.assertTrue(self.compare()["advisory"])
        with self.assertRaisesRegex(ValueError, "consumed"):
            self.compare()

    def test_pending_then_exact_hosted_agreement(self):
        self.job.update(status="queued", conclusion=None)
        self.start()
        self.assertEqual(self.compare()["status"], "pending")
        self.job.update(status="completed", conclusion="success")
        for change in (dict(conclusion="failure"), dict(run_attempt=1),
                       dict(created_at="2027-01-01T01:00:00Z")):
            with patch.dict(self.job, change), self.assertRaises(ValueError):
                self.compare()
        for bad in (dict(name="31-other"), dict(status="failed")):
            with patch.dict(self.files["RESULTS.json"]["results"][-1], bad), self.assertRaises(ValueError):
                self.zips[2] = archive(self.files)
                self.compare()
        with patch.dict(self.files["APK.json"], sha256="0"*64), self.assertRaises(ValueError):
            self.zips[2] = archive(self.files)
            self.compare()
        self.zips[2] = archive(self.files)
        result = self.compare()
        self.assertEqual((result["status"], result["build_attempt"], result["attempt"]), ("match", 1, 2))
        self.assertEqual((result["local_abi"], result["hosted_abi"]), ("arm64-v8a", "x86_64"))
        self.assertEqual(result["passed"], [self.names[i-1] for i in self.selected])
        for token in ("emulator-5554", str(self.root), ".log", "challenge"):
            self.assertNotIn(token, json.dumps(result))
