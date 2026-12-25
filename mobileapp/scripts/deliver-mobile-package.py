#!/usr/bin/env python3
"""Deliver a verified iOS/Android package: install locally first, else upload/return remote link."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import time
from urllib.parse import urlsplit

from delivery_source import DeliveryError, require_external_path

BUNDLE_ID = "com.gtmux.app"
INTERMEDIATES = ("App.xcarchive", "result.tar.gz", "logs")


def require(condition, reason):
    if not condition:
        raise DeliveryError(reason)


def sha256_file(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def ensure_private_dir(folder: Path) -> Path:
    try:
        resolved = require_external_path(folder)
    except ValueError as error:
        raise DeliveryError(str(error)) from error
    require(not folder.is_symlink(), "Work directory must not be a symlink")
    info = resolved.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.getuid()
            and info.st_mode & 0o077 == 0, "Use an existing owner-only (0700) work directory")
    return resolved


def ensure_regular_file(path: Path, label: str) -> os.stat_result:
    require(path.exists() and not path.is_symlink(), f"{label} is missing or a symlink")
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid(), f"{label} must be an owner-owned regular file")
    return info


def decrypt_and_unpack(encrypted: Path, identity: Path, unpack_dir: Path, run_cmd=subprocess.run) -> None:
    ensure_regular_file(encrypted, "Encrypted delivery archive")
    id_info = ensure_regular_file(identity, "Age private identity")
    require(stat.S_IMODE(id_info.st_mode) == 0o600, "Age private identity must be mode 0600")
    tar_path = unpack_dir / "result.tar.gz"
    if not (unpack_dir / "export" / "gtmux.ipa").exists():
        res = run_cmd(["age", "--decrypt", "-i", str(identity), "-o", str(tar_path), str(encrypted)],
                      capture_output=True, text=True)
        require(res.returncode == 0, "Age decryption failed")
        os.chmod(tar_path, 0o600)
        with tarfile.open(tar_path, "r:gz") as archive:
            for member in archive.getmembers():
                member_path = Path(member.name)
                require(not member_path.is_absolute() and ".." not in member_path.parts
                        and not member.issym() and not member.islnk() and not member.ischr()
                        and not member.isblk() and not member.isfifo(),
                        "Unsafe member inside delivery archive")
            archive.extractall(path=unpack_dir, filter="data")


def parse_publication(path: Path, package_path: Path | None, now: int) -> dict | None:
    if not path.exists():
        return None
    ensure_regular_file(path, "Publication metadata")
    data = json.loads(path.read_text(encoding="utf-8"))
    build = data.get("build") if isinstance(data, dict) else None
    inst = data.get("installation") if isinstance(data, dict) else None
    require(isinstance(build, dict) and isinstance(inst, dict), "Malformed publication.json")
    if package_path is not None:
        info = ensure_regular_file(package_path, "Mobile package")
        expected_sha = build.get("sha256")
        expected_bytes = build.get("bytes")
        require(sha256_file(package_path) == expected_sha, "Package SHA-256 does not match publication.json")
        require(type(expected_bytes) is int and info.st_size == expected_bytes, "Package byte size does not match publication.json")
    url = inst.get("url", "")
    parsed = urlsplit(url) if isinstance(url, str) else None
    require(parsed is not None and parsed.scheme == "https" and bool(parsed.hostname)
            and not parsed.username and not parsed.password and not parsed.query and not parsed.fragment
            and re.fullmatch(r"/install/[A-Za-z0-9_-]{16,256}", parsed.path or ""),
            "Invalid installation URL in publication.json")
    expires_at = inst.get("expiresAt")
    if not isinstance(expires_at, int) or expires_at <= now + 60:
        return {"expired": True, "build": build, "installation": inst}
    return {"expired": False, "build": build, "installation": inst}


def redact_install_url(url: str) -> str:
    parsed = urlsplit(url)
    return f"{parsed.scheme}://{parsed.netloc}/install/<redacted>"


def discover_ios_devices(run_cmd=subprocess.run, which=shutil.which):
    if not which("idevice_id") or not which("ideviceinstaller"):
        return {}, "missing_idevice_tools"
    found = {}
    for flag, transport in (("-l", "usb"), ("-n", "wireless")):
        res = run_cmd(["idevice_id", flag], capture_output=True, text=True)
        if res.returncode == 0:
            for line in res.stdout.splitlines():
                udid = line.strip()
                if udid and udid not in found:
                    found[udid] = transport
    return found, None


def verify_ios_installed(udid: str, transport: str, expected_version: str | None, run_cmd=subprocess.run) -> str:
    base = ["ideviceinstaller", "-u", udid] + (["-n"] if transport == "wireless" else [])
    xml_res = run_cmd([*base, "list", "--xml"], capture_output=True)
    if xml_res.returncode == 0 and xml_res.stdout:
        try:
            entries = plistlib.loads(xml_res.stdout)
            if isinstance(entries, list):
                for item in entries:
                    if isinstance(item, dict) and item.get("CFBundleIdentifier") == BUNDLE_ID:
                        ver = str(item.get("CFBundleShortVersionString") or "")
                        require(not expected_version or ver == expected_version,
                                f"Installed iOS version {ver!r} differs from expected {expected_version!r}")
                        return ver
        except plistlib.InvalidFileException:
            pass
    txt_res = run_cmd([*base, "-l"], capture_output=True, text=True)
    require(txt_res.returncode == 0 and BUNDLE_ID in txt_res.stdout,
            "Could not confirm com.gtmux.app on iOS device after install")
    if expected_version:
        require(
            re.search(rf"(?<![0-9.]){re.escape(expected_version)}(?![0-9.])", txt_res.stdout) is not None,
            f"Installed iOS listing did not confirm expected version {expected_version}",
        )
    return expected_version or "verified"


def try_install_ios(ipa: Path, target_device: str | None, expected_version: str | None,
                    run_cmd=subprocess.run, which=shutil.which):
    devices, tool_err = discover_ios_devices(run_cmd=run_cmd, which=which)
    if tool_err:
        return None, tool_err
    if not devices:
        return None, "no_reachable_device"
    if target_device:
        if target_device not in devices:
            return None, "target_device_unreachable"
        udid = target_device
    elif len(devices) == 1:
        udid = next(iter(devices))
    else:
        return None, "multiple_devices_specify_device"
    transport = devices[udid]
    cmd = ["ideviceinstaller", "-u", udid] + (["-n"] if transport == "wireless" else []) + ["install", str(ipa)]
    res = run_cmd(cmd, capture_output=True, text=True)
    if res.returncode != 0:
        return None, "direct_install_failed"
    installed_ver = verify_ios_installed(udid, transport, expected_version, run_cmd=run_cmd)
    return {"device_id": udid, "transport": transport, "installed_version": installed_ver}, None


def discover_android_devices(run_cmd=subprocess.run, which=shutil.which):
    if not which("adb"):
        return [], "missing_adb"
    res = run_cmd(["adb", "devices"], capture_output=True, text=True)
    if res.returncode != 0:
        return [], "adb_discovery_failed"
    serials = []
    for line in res.stdout.splitlines()[1:]:
        parts = line.split()
        if len(parts) >= 2 and parts[1] == "device" and not parts[0].startswith("emulator-"):
            serials.append(parts[0])
    return serials, None


def try_install_android(apk: Path, target_device: str | None, expected_version: str | None,
                        run_cmd=subprocess.run, which=shutil.which):
    require(not (target_device or "").startswith("emulator-"), "Refusing emulator serial for physical delivery")
    serials, tool_err = discover_android_devices(run_cmd=run_cmd, which=which)
    if tool_err:
        return None, tool_err
    if not serials:
        return None, "no_reachable_device"
    if target_device:
        if target_device not in serials:
            return None, "target_device_unreachable"
        serial = target_device
    elif len(serials) == 1:
        serial = serials[0]
    else:
        return None, "multiple_devices_specify_device"
    res = run_cmd(["adb", "-s", serial, "install", "-r", str(apk)], capture_output=True, text=True)
    if res.returncode != 0:
        return None, "direct_install_failed"
    dump = run_cmd(["adb", "-s", serial, "shell", "dumpsys", "package", BUNDLE_ID], capture_output=True, text=True)
    require(dump.returncode == 0, "Could not query installed Android package")
    match = re.search(r"versionName=([^\s]+)", dump.stdout)
    require(match is not None, "Installed Android package missing versionName")
    installed_ver = match.group(1)
    require(not expected_version or installed_ver == expected_version,
            f"Installed Android version {installed_ver!r} differs from expected {expected_version!r}")
    return {"device_id": serial, "transport": "adb", "installed_version": installed_ver}, None


def publish_or_relink(platform: str, work_dir: Path, package: Path, verification: Path | None,
                      uploader: Path | None, config: Path | None, existing_build_id: str | None,
                      now: int, run_cmd=subprocess.run) -> dict:
    require(uploader is not None, "No valid publication.json present; provide --uploader to publish remote install link")
    publisher_script = Path(__file__).with_name("test-publisher.py")
    stamp = str(time.time_ns())
    pub_out = work_dir / f"publication-{stamp}.json"
    pub_log = work_dir / f"publication-{stamp}.log"
    receipt_path = work_dir / "receipt.json"
    cmd = [sys.executable, str(publisher_script), "--platform", platform]
    if config is not None:
        cmd.extend(["--config", str(config)])
    cmd.extend(["run", "--uploader", str(uploader), "--output", str(pub_out), "--log", str(pub_log), "--"])
    if existing_build_id:
        cmd.extend(["link", "--build", existing_build_id])
    else:
        cmd.extend(["publish", str(package)])
        if platform == "android":
            require(verification is not None, "Android publication requires --verification VERIFICATION.json")
            ensure_regular_file(verification, "Android verification receipt")
            cmd.extend(["--android-verification", str(verification), "--available-days", "90"])
        # The uploader resumes an interrupted publish from this same receipt.
        cmd.extend(["--receipt", str(receipt_path)])
    res = run_cmd(cmd, capture_output=True, text=True)
    require(res.returncode == 0, "Remote publication via test-publisher.py failed; inspect private log in work directory")
    canonical = work_dir / "publication.json"
    parsed = parse_publication(pub_out, package, now)
    require(parsed is not None and not parsed["expired"], "Published installation link is missing or already expired")
    os.chmod(pub_out, 0o600)
    os.replace(pub_out, canonical)
    return parsed


def prune_intermediates(work_dir: Path) -> list[str]:
    removed = []
    for name in INTERMEDIATES:
        target = work_dir / name
        if target.is_symlink() or not target.exists():
            continue
        if target.is_dir():
            shutil.rmtree(target)
        else:
            target.unlink()
        removed.append(name)
    return removed


def deliver(platform: str, work_dir: Path, *, audience: str = "receipt", package: Path | None = None,
            verification: Path | None = None, encrypted: Path | None = None, identity: Path | None = None,
            device: str | None = None, link_only: bool = False, uploader: Path | None = None,
            config: Path | None = None, prune: bool = False, now: int | None = None,
            run_cmd=subprocess.run, which=shutil.which) -> dict:
    require(platform in ("ios", "android"), "Unsupported platform")
    require(audience in ("receipt", "user"), "Unsupported audience")
    current_now = int(time.time()) if now is None else int(now)
    resolved_dir = ensure_private_dir(work_dir)
    if encrypted is not None or identity is not None:
        require(platform == "ios" and encrypted is not None and identity is not None,
                "Both --encrypted and --identity are required together for iOS archive extraction")
        decrypt_and_unpack(encrypted, identity, resolved_dir, run_cmd=run_cmd)

    pkg_path = package if package is not None else (
        resolved_dir / "export" / "gtmux.ipa" if platform == "ios" else resolved_dir / "gtmux.apk"
    )
    pkg_info = ensure_regular_file(pkg_path, "Mobile package")
    pkg_sha = sha256_file(pkg_path)

    expected_version = None
    if platform == "android" and verification is not None:
        ensure_regular_file(verification, "Android verification receipt")
        ver_data = json.loads(verification.read_text(encoding="utf-8"))
        require(isinstance(ver_data, dict), "Malformed Android verification receipt")
        if "apk" in ver_data:
            apk = ver_data["apk"]
            require(isinstance(apk, dict) and type(apk.get("bytes")) is int
                    and apk["bytes"] == pkg_info.st_size, "Signed APK size differs from VERIFICATION.json")
            rec_sha = apk.get("sha256")
        else:
            # Earlier verifiers used a flat digest.
            rec_sha = ver_data.get("apk_sha256") or ver_data.get("sha256")
        require(rec_sha == pkg_sha, "Signed APK SHA-256 differs from VERIFICATION.json")
        if isinstance(ver_data.get("version"), str):
            expected_version = ver_data["version"]

    pub_path = resolved_dir / "publication.json"
    pub = parse_publication(pub_path, pkg_path, current_now)
    if pub is not None and isinstance(pub["build"].get("version"), str):
        expected_version = pub["build"]["version"]

    direct_skip_reason = "link_only_requested" if link_only else None
    local_result = None
    if not link_only:
        if platform == "ios":
            local_result, direct_skip_reason = try_install_ios(
                pkg_path, device, expected_version, run_cmd=run_cmd, which=which)
        else:
            local_result, direct_skip_reason = try_install_android(
                pkg_path, device, expected_version, run_cmd=run_cmd, which=which)

    if local_result is not None:
        pruned = prune_intermediates(resolved_dir) if prune else []
        out = {
            "platform": platform,
            "outcome": "installed_locally",
            "device_id": local_result["device_id"],
            "transport": local_result["transport"],
            "version": local_result["installed_version"],
            "build": pub["build"].get("build") if pub else None,
            "package_bytes": pkg_info.st_size,
            "package_sha256": pkg_sha,
            "pruned": pruned,
        }
        return out

    if pub is None or pub["expired"]:
        existing_build_id = None
        if pub is not None and isinstance(pub["build"].get("id"), str):
            existing_build_id = pub["build"]["id"]
        elif (resolved_dir / "receipt.json").exists():
            ensure_regular_file(resolved_dir / "receipt.json", "Upload receipt")
            rec = json.loads((resolved_dir / "receipt.json").read_text(encoding="utf-8"))
            if isinstance(rec, dict) and isinstance(rec.get("buildId") or rec.get("id"), str):
                existing_build_id = rec.get("buildId") or rec.get("id")
        pub = publish_or_relink(
            platform, resolved_dir, pkg_path, verification, uploader, config,
            existing_build_id, current_now, run_cmd=run_cmd)

    pruned = prune_intermediates(resolved_dir) if prune else []
    build = pub["build"]
    inst = pub["installation"]
    result = {
        "platform": platform,
        "outcome": "remote_install_link",
        "direct_skip_reason": direct_skip_reason,
        "bundle_id": build.get("bundleId", BUNDLE_ID),
        "version": build.get("version", expected_version),
        "build": build.get("build"),
        "build_id": build.get("id"),
        "package_bytes": pkg_info.st_size,
        "package_sha256": pkg_sha,
        "installation_id": inst.get("id"),
        "expires_at": inst.get("expiresAt"),
        "publication_file": str(pub_path),
        "pruned": pruned,
    }
    if audience == "user":
        result["installation_url"] = inst["url"]
        result["instruction"] = "Return installation_url directly to the user in the private conversation reply."
    else:
        result["installation_url_redacted"] = redact_install_url(inst["url"])
    return result


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--platform", choices=("ios", "android"), required=True)
    parser.add_argument("--work-dir", "--unpack-dir", dest="work_dir", type=Path, required=True,
                        help="owner-only 0700 directory outside gtmux state holding unpacked/signed artifacts")
    parser.add_argument("--audience", choices=("receipt", "user"), default="receipt",
                        help="receipt redacts URL tokens for HQ/logs; user emits installation_url for direct user handoff")
    parser.add_argument("--package", type=Path, help="explicit signed IPA or APK path")
    parser.add_argument("--verification", type=Path, help="Android VERIFICATION.json path when publishing APK")
    parser.add_argument("--encrypted", type=Path, help="optional ios-delivery.tar.gz.age to decrypt into --work-dir")
    parser.add_argument("--identity", type=Path, help="age private identity (0600) paired with --encrypted")
    parser.add_argument("--device", help="target paired iOS UDID or physical Android serial")
    parser.add_argument("--link-only", action="store_true", help="skip local device probe and deliver remote install link")
    parser.add_argument("--uploader", type=Path, help="ccy.dev distribution/scripts/builds.py path if upload is needed")
    parser.add_argument("--config", type=Path, help="optional private publisher config path")
    parser.add_argument("--prune-intermediates", action="store_true",
                        help="remove App.xcarchive, result.tar.gz and logs after verifying package and publication")
    args = parser.parse_args(argv)
    os.umask(0o077)
    try:
        out = deliver(
            args.platform, args.work_dir, audience=args.audience, package=args.package,
            verification=args.verification, encrypted=args.encrypted, identity=args.identity,
            device=args.device, link_only=args.link_only, uploader=args.uploader,
            config=args.config, prune=args.prune_intermediates,
        )
        print(json.dumps(out, indent=2, ensure_ascii=False))
        return 0
    except (DeliveryError, OSError, ValueError, KeyError, tarfile.TarError) as error:
        reason = str(error) if isinstance(error, DeliveryError) else type(error).__name__
        print(f"Mobile package handoff failed: {reason}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
