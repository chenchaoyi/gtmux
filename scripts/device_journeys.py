"""Run reviewed WebdriverIO journeys. Only synthetic fixtures enter public receipts."""
import argparse
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import shutil
import subprocess
import sys
import time

from acceptance_cases import record
from apple_storage import HOSTED_SIMULATOR_DISK_GIB, LOCAL_DISK_GIB
from macos_release_source import require

MOBILE = Path(__file__).resolve().parents[1] / 'mobileapp'
# Stable titles are independent of the Jest execution order and simulator UDID.
IPHONE = {
    'composer-photo-markup': {
        'a library photo goes through markup and reaches the Mac with the message': 'photo-markup-drawn'},
    'answer-options': {
        'renders the agent’s own words, sends the digit, and the session stops waiting': 'ans-2-answered'},
    'edge-states': {
        'an empty fleet says so instead of showing an empty frame': 'edge-1-empty-fleet',
        'a task with no spaces does not push the row off the screen': 'edge-2-long-task',
        'a guest sees the fleet and none of the supervisor': 'edge-3-guest',
        'an empty knowledge base opens and says nothing is recorded': 'edge-4-hq-no-knowledge'},

    'smoke': {'smoke launches to the connection page and rejects an unreachable server': 'smoke-bad-server'},
    'radar': {'radar (debug-driven) auto-pairs, opens a pane, and the network calls are recorded': 'detail'},
    'usage-sheet': {'usage sheet opens from the usage door and shows the plan': 'usage-sheet'},
    'usage-clarity': {
        f'usage capacity and output hierarchy keeps historical capacity inspectable and output separate ({lang}/{theme})':
        f'usage-{lang}-{theme}-expanded' for lang in ('zh', 'en') for theme in ('dark', 'light')},
    'send-feedback': {
        'a refusal names the pane someone is typing in': 'sf-1-draft-refusal',
        'a send into a running session says it went, and that the agent may finish first': 'sf-2-busy-note'},
    'server-switch': {
        'a launch from a notification does not pull a later server switch back': 'server-switch-launched-from-notification',
        'without a launch notification, a switch goes where it is pointed': 'server-switch-stays-on-beta'},
}
IPAD = {'ipad-demo': {'the demo on an iPad is the regular shell over sample data': '13-demo-hq-tasks'}}
MATRIX = {'iphone': IPHONE, 'ipad': IPAD}


SMOKE = {name: IPHONE[name] for name in ('smoke', 'radar', 'send-feedback')}
PROFILES = {'full': MATRIX, 'smoke': {'iphone': SMOKE}, 'duo': {'iphone': IPHONE}}
DUO = 'com.apple.CoreSimulator.SimDeviceType.iPhone-Duo'


def required(profile='full'):
    return {record(file + '.test.ts', title, 'pass')['id']: (device, shot)
            for device, suites in PROFILES[profile].items() for file, titles in suites.items()
            for title, shot in titles.items()}


def verify(rows, profile='full'):
    expected = required(profile)
    seen = set()
    for row in rows:
        key = row['id']
        require(key in expected or (row['result'] in ('skip', 'todo') and not row.get('capture')),
                'Unexpected simulator case')
        require(key not in seen, 'Duplicate iOS result')
        seen.add(key)
        if key in expected:
            device, shot = expected[key]
            require(row['result'] == 'pass' and row.get('device') == device
                    and row.get('capture') == shot + '.png'
                    and re.fullmatch('[a-f0-9]{64}', row.get('sha256', '')),
                    'Missing or skipped mobile journey ' + shot)
    require(not expected.keys() - seen, 'Missing required iOS scenarios')


def command(*args, **kwargs):
    return subprocess.check_output(list(map(str, args)), text=True, **kwargs).strip()


def sim(*args, timeout=240):
    options = {'stderr': subprocess.STDOUT} if args[0] == 'bootstatus' else {}
    return command('xcrun', 'simctl', *args, timeout=timeout, **options)


def boot_simulator(udid, probe=False):
    output = sim('bootstatus', udid, '-b', timeout=600)
    # CoreSimulator can exit zero with a terminal migration failure.
    degraded = 'Data Migration Failed' in output or bool(re.search(r'Status=3,\s*isTerminal=YES', output))
    if degraded:
        print('Simulator migration failed. Checking application launch.', file=sys.stderr)
    if probe or degraded:
        app = 'com.apple.Preferences'
        pid = sim('launch', udid, app, timeout=60)
        require(re.fullmatch(r'com\.apple\.Preferences: [1-9]\d*', pid), 'Simulator failed to launch Settings')
        sim('terminate', udid, app, timeout=30)
    return degraded


@contextmanager
def disposable_simulator(name, selected):
    runtime, kind, _ = selected
    udid = sim('create', name, kind, runtime)
    # Never pass an alias or a diagnostic to a lifecycle command.
    require(re.fullmatch(r'[0-9a-fA-F]{8}-(?:[0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}', udid),
            'No disposable simulator UUID returned')
    failed = True
    try:
        yield udid
        failed = False
    finally:
        try:
            sim('shutdown', udid, timeout=60)
        except (OSError, subprocess.SubprocessError):
            # Boot may have failed before the device started.
            pass
        try:
            sim('delete', udid, timeout=60)
        except (OSError, subprocess.SubprocessError):
            if not failed:
                raise
            print('Disposable simulator cleanup also failed.', file=sys.stderr)


def probe_simulator(selected):
    _, kind, version = selected
    with disposable_simulator('gtmux-readiness', selected) as udid:
        degraded = boot_simulator(udid, probe=True)
        return dict(model=kind, version=version, launch=True, migrationWarning=degraded)


def prepare_simulator(udid, app, checkpoint):
    # Boot and monitor in one call. The simulator can still be provisioning
    # services when a separate boot command returns on a cold runner.
    checkpoint('boot')
    boot_simulator(udid)
    checkpoint('install')
    # Match the Store capture budget for the first install on a fresh device.
    sim('install', udid, app, timeout=900)
    checkpoint('verify-install')
    query = ('get_app_container', udid, 'com.gtmux.app', 'app')
    try:
        installed = sim(*query)
    except subprocess.TimeoutExpired:
        # A cold CoreSimulator service can stall after install. Only repeat
        # the read, never the install, a failed assertion or a journey.
        checkpoint('retry-verify-install')
        installed = sim(*query, timeout=120)
    require(Path(installed).suffix == '.app', 'Simulator app was not installed')


def target(device, info, duo=False):
    preferred = 'iPhone 17 Pro' if device == 'iphone' else 'iPad Pro 13-inch (M5)'
    candidates = []
    for runtime in info['runtimes']:
        if runtime['isAvailable'] is not True or '.iOS-' not in runtime['identifier']:
            continue
        version = tuple(map(int, runtime['version'].split('.')))
        for model in runtime.get('supportedDeviceTypes', ()):
            if not model['name'].lower().startswith(device) or (model['identifier'] == DUO) != duo:
                continue
            rank = (version, model['name'] == preferred, model['identifier'])
            candidates.append((rank, (runtime['identifier'], model['identifier'], runtime['version'])))
    if not candidates:
        raise RuntimeError('No compatible simulator runtime for ' + ('iPhone Duo' if duo else device))
    return max(candidates)[1]


def targets(profile):
    info = json.loads(sim('list', '-j'))
    return {device: target(device, info, profile == 'duo') for device in PROFILES[profile]}


def ios_lane(device, app, out, selected, suites, built_runtime=None):
    runtime, kind, version = selected
    harness = runpy.run_path(str(MOBILE / 'scripts/capture-store-assets.py'))
    start = time.monotonic()

    def checkpoint(phase):
        harness['progress'](out, phase, slot=device, model=kind, runtime=version,
                            elapsedSeconds=round(time.monotonic() - start, 1),
                            freeMiB=shutil.disk_usage(out).free // 1024**2)

    checkpoint('create')
    with disposable_simulator('gtmux-qa-' + device, selected) as udid:
        prepare_simulator(udid, app, checkpoint)
        if 'composer-photo-markup' in suites:
            checkpoint('seed-photo')
            sim('addmedia', udid, MOBILE / 'ios/GtmuxMobile/Images.xcassets/AppIcon.appiconset/icon-1024-tinted.png')
        # Compile outside the Appium session deadline. The next device can reuse
        # this build only for the identical runtime in this fresh run directory.
        if built_runtime != runtime:
            home = (MOBILE / 'node_modules').resolve(strict=True).parent
            harness['prebuild_wda'](home, udid, out, device, version)
        env = {k: v for k, v in os.environ.items() if not k.startswith('GTMUX_E2E_')}
        env.update(GTMUX_E2E_CAPTURE_CI='1', GTMUX_E2E_OS=version,
                   GTMUX_E2E_UDID=udid, GTMUX_E2E_DEVICE='gtmux-qa-' + device,
                   GTMUX_E2E_SOFT_KEYBOARD='1', GTMUX_E2E_ACCEPT_ALERTS='1',
                   GTMUX_E2E_WDA_DERIVED=str(out / 'wda'), GTMUX_E2E_APPIUM_PORT='14721',
                   GTMUX_E2E_WDA_PORT='18471')
        # Local XCTest can fail to initialize accessibility without a Simulator window.
        if os.getenv('GITHUB_ACTIONS') == 'true' or os.getenv('GTMUX_E2E_HEADLESS') == '1':
            env['GTMUX_E2E_HEADLESS'] = '1'
        checkpoint('appium')
        result = out / (device + '.json')
        # Cold hosted simulator launches can consume the default two-minute
        # Jest budget before the foreground/background cycle finishes.
        args = ['npm', 'run', 'test:e2e', '--', '--testTimeout=300000', '--runTestsByPath']
        args.extend('e2e/__tests__/' + f + '.test.ts' for f in suites)
        started = time.time_ns()
        subprocess.run(args + ['--testLocationInResults', '--json', '--outputFile', str(result)],
                       env=env, cwd=MOBILE, check=True)
        root = MOBILE / '.e2e-artifacts'
        shots = root / 'ipad' if device == 'ipad' else (root / 'latest').resolve()
        require(shots.parent == root, 'Invalid screenshot directory')
        rows = extract(device, json.loads(result.read_text()), shots, out, started)
        for row in rows:
            row.update(model=kind, runtime=runtime)
        checkpoint('verified')
        return rows


def pixels(path):
    # Fixed-size RGB sample for human review, independent of PNG compression.
    import struct
    import tempfile
    with tempfile.TemporaryDirectory() as tmp:
        bmp = Path(tmp) / 'sample.bmp'
        command('sips', '-z', '16', '16', '-s', 'format', 'bmp', path, '--out', bmp)
        data = bmp.read_bytes()
    start, = struct.unpack_from('<I', data, 10)
    width, height, _, bits = struct.unpack_from('<iiHH', data, 18)
    require(width == abs(height) == 16 and bits in (24, 32), 'Unknown pixel layout')
    return b''.join(data[i:i+3] for i in range(start, start+256*(bits//8), bits//8)).hex()


def extract(device, results, shots, out, started):
    rows = []
    require(results['success'] and results['numFailedTestSuites'] == 0, 'Failed simulator suite')
    for suite in results['testResults']:
        name = Path(suite['name']).name
        require(name.endswith('.test.ts') and name[:-8] in MATRIX[device], 'Unexpected suite')
        for case in suite['assertionResults']:
            status = {'passed': 'pass', 'pending': 'skip', 'todo': 'todo'}[case['status']]
            row = record(name, case['fullName'], status)
            row.update(device=device, duration=case.get('duration') or 0)
            shot = MATRIX[device][name[:-8]].get(case['fullName'])
            if shot:
                path = shots / (shot + '.png')
                require(not path.is_symlink() and path.stat().st_mtime_ns >= started
                        and 0 < path.stat().st_size < 8_000_000, 'Invalid capture ' + shot)
                image = path.read_bytes()
                require(image.startswith(b'\x89PNG\r\n\x1a\n'), 'Invalid PNG')
                (out / 'screens').mkdir(exist_ok=True)
                (out / 'screens' / path.name).write_bytes(image)
                row.update(sample=pixels(path), capture=path.name, sha256=hashlib.sha256(image).hexdigest())
            rows.append(row)
    return rows


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('platform', choices=['ios', 'android', 'macos'])
    parser.add_argument('--profile', choices=PROFILES, default='full')
    checks = parser.add_mutually_exclusive_group()
    checks.add_argument('--preflight', action='store_true')
    checks.add_argument('--probe', action='store_true', help='Boot a disposable simulator and verify Settings launches')
    parser.add_argument('--output', type=Path)
    parser.add_argument('--app', type=Path)
    args = parser.parse_args()
    if args.platform != 'ios' and (args.probe or args.preflight or args.profile != 'full'):
        parser.error('Simulator profiles require iOS')
    if args.preflight or args.probe:
        try:
            selected = targets(args.profile)
        except RuntimeError as exc:
            raise SystemExit(f'{exc}. Check xcrun simctl list runtimes in the account running the tests. '
                             'A Ready disk image alone is insufficient.') from None
        except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError, AttributeError):
            raise SystemExit('Cannot query CoreSimulator. Check xcrun simctl list in the test account.') from None
        if os.getenv('GITHUB_ACTIONS') != 'true' and shutil.disk_usage(Path.home()).free < LOCAL_DISK_GIB * 1024**3:
            raise SystemExit(f'Need {LOCAL_DISK_GIB} GiB available for a disposable simulator.')
        if args.probe:
            try:
                selected = {device: probe_simulator(choice) for device, choice in selected.items()}
            except (OSError, subprocess.SubprocessError, ValueError):
                raise SystemExit('Simulator readiness probe failed. Check boot, launch and cleanup in the test account.') from None
        print(json.dumps(selected))
        return
    if not args.output or not args.app:
        parser.error('--output and --app are required')
    out = args.output.resolve()
    app = args.app.resolve(strict=True)
    out.mkdir(parents=True, exist_ok=args.platform == 'android')
    require(not (out / 'RESULTS.json').exists(), 'Choose a fresh results directory')
    source = command('git', 'rev-parse', 'HEAD', cwd=MOBILE)
    hosted = os.getenv('GITHUB_ACTIONS') == 'true'
    if hosted:
        require(os.environ['GITHUB_SHA'] == source, 'Wrong checkout')
    receipt = dict(source=source, origin='actions' if hosted else 'local',
                   run=int(os.getenv('GITHUB_RUN_ID', '0')), attempt=int(os.getenv('GITHUB_RUN_ATTEMPT', '0')))
    if args.platform == 'macos':
        require(not hosted and sys.platform == 'darwin', 'Desktop acceptance needs a local Mac')
        data = json.loads(command('swift', Path(__file__).with_name('menubar-smoke.swift'), app, timeout=90))
        require(data['scenario'] == 'menubar-open-close' and data['status'] == 'pass', 'Missing AX receipt')
        receipt.update(kind='menubar', version=data['version'], cases=[record('menubar', data['scenario'], 'pass')])
    elif args.platform == 'android':
        require(os.environ.get('ANDROID_SERIAL', '').startswith('emulator-'), 'Choose an Android emulator')
        subprocess.run(['npm', 'run', 'test:e2e:android'], cwd=MOBILE,
                       env=dict(os.environ, GTMUX_ANDROID_APK=str(app), GTMUX_ANDROID_E2E_OUTPUT=str(out)),
                       check=True)
        result = json.loads((out / 'RESULTS.json').read_text())['results']
        receipt.update(kind='android-emulator', cases=[record('android-emulator', r['name'],
                       {'passed': 'pass', 'not-run': 'skip'}[r['status']]) for r in result])
    else:
        require(sys.platform == 'darwin' and shutil.which('xcrun') and app.is_dir(), 'Requires a Mac simulator build')
        minimum = HOSTED_SIMULATOR_DISK_GIB if hosted else LOCAL_DISK_GIB
        volumes = (out,) if hosted else (out, Path.home())
        rows = []
        for device, selected in targets(args.profile).items():
            require(all(shutil.disk_usage(p).free >= minimum * 1024**3 for p in volumes),
                    f'Need {minimum} GiB available for a disposable simulator')
            rows += ios_lane(device, app, out, selected, PROFILES[args.profile][device],
                             rows[-1]['runtime'] if rows else None)
        verify(rows, args.profile)
        kind = 'mobile-e2e' if args.profile == 'full' else 'ios-' + args.profile
        # Checkpoints have already been written by this run in a fresh directory.
        receipt.update(kind=kind, cases=rows)
        try:
            events = [json.loads(line) for line in (out / 'progress.jsonl').read_text().splitlines()]
            receipt['events'] = [{key: e[key] for key in ('time', 'slot', 'phase')} for e in events]
        except (OSError, ValueError, KeyError, TypeError):
            print('Simulator phase timing unavailable', file=sys.stderr)
        if not hosted and os.getenv('GTMUX_IOS_LOCAL_START'):
            receipt['localStart'] = os.environ['GTMUX_IOS_LOCAL_START']
            if os.getenv('GTMUX_IOS_FALLBACK_JOB'):
                receipt['fallbackJob'] = int(os.environ['GTMUX_IOS_FALLBACK_JOB'])
        print(f'{kind}: {len(required(args.profile))} required screenshots verified')
    if not hosted:
        receipt['checkoutDirty'] = bool(command('git', 'status', '--porcelain', cwd=MOBILE))
        receipt['buildVerified'] = False
    (out / (receipt['kind'] + '.json')).write_text(json.dumps(receipt))


if __name__ == '__main__':
    main()
