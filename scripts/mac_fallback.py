"""Operator-side recovery for an unallocated Apple runner. No daemon or remote shell."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import tempfile
import time

from apple_storage import LOCAL_DISK_GIB
from ci_recovery import CAPACITY
from macos_release_source import REPO, TAG, gh, recovery, require
import release_acceptance as reports

ROOT = Path(__file__).resolve().parents[1]
APP = 'menu-bar app (macOS)'


def output(*args):
    return subprocess.check_output(args, text=True, stderr=subprocess.DEVNULL, timeout=90).strip()


def current():
    return output('git', 'rev-parse', 'HEAD')


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def capacity(job, notes):
    return (job['status'] == 'completed' and job['conclusion'] == 'cancelled'
            and job.get('runner_id') == 0 and job.get('steps') == []
            and job['labels'] == ['xcode-27'] and len(notes) < 100
            and [n['message'] for n in notes if n['annotation_level'] != 'notice'] == [CAPACITY])


def idle(runs):
    return bool(runs) and all(r['status'] == 'completed' for r in runs)


def unallocated(tag, definition, source, before_build=False):
    require(gh('git/ref/heads/main')['object']['sha'] == definition, 'Refresh the reviewed release tools')
    proof = recovery(tag, definition, before_build=before_build)
    require(proof['source'] == source, 'Product source mismatch')
    run = int(proof['cli_run'])
    rows = gh('actions/workflows/release.yml/runs?per_page=100')['workflow_runs']
    require(idle(rows) and not any(r['status'] != 'completed' for r in
            gh('actions/workflows/release-mirror.yml/runs?per_page=100')['workflow_runs']), 'Wait for active hosted publishers')
    original = next(r for r in rows if r['id'] == run)
    jobs = reports.pages(gh, run, 'jobs', 'filter=latest&')
    require(all(j['name'] == APP or j['conclusion'] in ('success', 'skipped') for j in jobs),
            'Independent release failure')
    app, = [j for j in jobs if j['name'] == APP]
    require(app['head_sha'] == source and app['run_id'] == run
            and app['run_attempt'] == original['run_attempt']
            and capacity(app, gh(f"check-runs/{app['id']}/annotations?per_page=100")),
            'No confirmed hosted allocation failure')
    return run, app


def signing_identity():
    identity = os.environ.get('GTMUX_SIGN_ID', '')
    certs = re.findall(r'"(Developer ID Application: [^"]+)"',
                       output('security', 'find-identity', '-v', '-p', 'codesigning'))
    if identity:
        certs = [s for s in certs if s == identity]
    require(len(certs) == 1, 'Select one available Developer ID Application with GTMUX_SIGN_ID')
    return certs[0]


def signing_team():
    team = signing_identity()[-11:-1]
    require(re.fullmatch('[A-Z0-9]{10}', team), 'Invalid Developer ID team')
    return team


def prerequisites(system, free, ram, tools, settings):
    issues = []
    if system != 'Darwin':
        issues.append('macOS')
    if free < LOCAL_DISK_GIB * 1024**3:
        issues.append(f'{LOCAL_DISK_GIB} GiB free disk')
    if ram < 8 * 1024**3:
        issues.append('8 GiB RAM')
    issues += [k for k in tools if not tools[k]]
    issues += [k for k in settings if not settings[k]]
    return issues


def preflight():
    env = os.environ
    tools = {name: shutil.which(name) for name in
             'gh git go xcodebuild xcrun codesign security spctl ditto openssl'.split()}
    ram = int(output('sysctl', '-n', 'hw.memsize')) if platform.system() == 'Darwin' else 0
    issues = prerequisites(platform.system(), min(shutil.disk_usage(p).free for p in
                           (ROOT, tempfile.gettempdir())), ram, tools,
                           {k: env.get(k) for k in ('GTMUX_TUNNEL_REG', 'GTMUX_RELAY_TOKEN')})
    if not issues:
        api = [env.get(k) for k in ('GTMUX_NOTARY_KEY', 'GTMUX_NOTARY_KEY_ID', 'GTMUX_NOTARY_ISSUER')]
        if not any(api) and not env.get('GTMUX_NOTARY_PROFILE'):
            api = [env.get(k) for k in ('ASC_KEY_PATH', 'ASC_KEY_ID', 'ASC_ISSUER_ID')]
        auth = (['--key', api[0], '--key-id', api[1], '--issuer', api[2]] if all(api)
                else ['--keychain-profile', env.get('GTMUX_NOTARY_PROFILE', 'gtmux-notary')])
        checks = {
            'Developer ID': signing_team,
            'signed mirror configuration': mirror_env,
            'Xcode SDK': lambda: output('xcrun', '--sdk', 'macosx', '--show-sdk-path'),
            'Xcode setup': lambda: output('xcodebuild', '-checkFirstLaunchStatus'),
            'Go toolchain': lambda: output('python3', 'scripts/check_go_security.py'),
            'Apple notary': lambda: output('xcrun', 'notarytool', 'history', *auth, '--output-format', 'json'),
            'public Git identity': lambda: output('python3', 'mobileapp/scripts/release-preflight.py', '--identity-only'),
        }
        for repo in (REPO, 'chenchaoyi/homebrew-tap'):
            checks[repo] = lambda repo=repo: require(
                output('gh', 'api', 'repos/' + repo, '--jq', '.permissions.push') == 'true', 'No push access')
        for name, check in checks.items():
            try:
                check()
            except (OSError, ValueError, subprocess.SubprocessError):
                issues.append(name)
    require(not issues, 'Hosted only. Missing or unavailable: ' + ', '.join(issues))
    print('Mac build prerequisites available', flush=True)


def verify_identity(details, team):
    require(re.fullmatch(r'[A-Z0-9]{10}', team)
            and 'TeamIdentifier=' + team in details.splitlines()
            and 'Identifier=com.gtmux.menubar' in details.splitlines()
            and '\nAuthority=Developer ID Application:' in details, 'Unexpected signing identity')


def verify_zip(path, tag):
    require(platform.system() == 'Darwin', 'Local validation requires a trusted Mac')
    with tempfile.TemporaryDirectory() as temp:
        app = Path(temp) / 'Gtmux.app'
        output('ditto', '-x', '-k', path, temp)
        require(not app.is_symlink() and output('/usr/libexec/PlistBuddy', '-c',
                'Print CFBundleShortVersionString', app/'Contents/Info.plist') == tag[1:], 'Wrong Mac version')
        output('codesign', '--verify', '--strict', '--deep', app)
        details = subprocess.check_output(['codesign', '-dvvv', app], stderr=subprocess.STDOUT, text=True)
        verify_identity(details, signing_team())
        output('xcrun', 'stapler', 'validate', app)
        output('spctl', '--assess', '--type', 'execute', app)
        for name in ('GtmuxBar', 'gtmux'):
            binary = app/'Contents/MacOS'/name
            require(set(output('xcrun', 'lipo', '-archs', binary).split()) == {'arm64', 'x86_64'},
                    'Universal binaries required')
        return digest(app/'Contents/MacOS/GtmuxBar')


def bound(report, tag, source, sha, run, ci):
    return (report.get('local') is True and report['source'] == source and report['tag'] == tag
            and report['mac_sha256'] == sha and report['cli_run'] == run
            and all(report['ci'][k] == ci[k] for k in ('run', 'attempt', 'cases', 'jobs')))


def validate_local(tag, source, definition, archive, downloaded, metadata):
    run, app = unallocated(tag, definition, source)
    sha = digest(downloaded)
    require(not archive.is_symlink() and archive.is_file() and sha == digest(archive),
            'Published bytes differ from original local build')
    assets = {a['name']: a for a in metadata['assets']}
    mac = assets[downloaded.name]
    require(mac['digest'] == 'sha256:' + sha, 'Published digest mismatch')
    binary = verify_zip(downloaded, tag)
    prefix = f"acceptance-{tag}-local-{mac['id']}"
    for ext in ('.html', '.md', '.json'):
        asset = assets[prefix + ext]
        require(0 < asset['size'] <= 32000000, 'Unusable report')
        raw = subprocess.check_output(['gh', 'release', 'download', tag, '-R', REPO, '-p', asset['name'], '-O', '-'])
        require(asset['digest'] == 'sha256:' + hashlib.sha256(raw).hexdigest(), 'Report digest mismatch')
    ci = reports.collect(source)
    require(bound(json.loads(raw), tag, source, sha, run, ci), 'Unbound acceptance record')
    return run, app, ci, binary


def elapsed(job, field):
    def parsed(value):
        return datetime.fromisoformat(value.replace('Z', '+00:00'))
    if field == 'started_at':
        step = next((s['started_at'] for s in job.get('steps', []) if s.get('started_at')), None)
        if step:
            return max(0, int((parsed(step) - parsed(job['created_at'])).total_seconds()))
    end = parsed(job[field]) if job.get(field) else datetime.now(timezone.utc)
    return max(0, int((end - parsed(job['created_at'])).total_seconds()))


def queued(job, threshold):
    # Pending jobs can report null. This only probes readiness. Publication requires capacity().
    return (job['status'] == 'queued' and 'runner_id' in job and job['runner_id'] in (None, 0)
            and job.get('steps') == []
            and elapsed(job, 'completed_at') >= threshold)


def verify_snapshot(tag, source, definition, run, expected):
    require(unallocated(tag, definition, source)[0] == run, 'Release attempt changed')
    live = gh('releases/tags/' + tag)
    actual = {a['name']: (a['id'], a['digest']) for a in live['assets']}
    require(all(actual.get(a['name']) == (a['id'], a['digest']) for a in expected['assets']),
            'Release changed during verification')


def installation(directory, tag, binary):
    import tarfile
    installed = Path.home()/'Applications/Gtmux.app/Contents/MacOS/GtmuxBar'
    cli = shutil.which('gtmux')
    arch = {'arm64': 'arm64', 'x86_64': 'amd64'}.get(platform.machine())
    result = {'mac': 'unobserved', 'cli': 'unobserved'}
    if installed.is_file():
        result['mac'] = 'matched' if digest(installed) == binary else 'different'
    if cli and arch:
        with tarfile.open(directory/f'gtmux-{tag[1:]}-darwin-{arch}.tar.gz') as archive:
            member = archive.getmember('gtmux')
            require(member.isfile() and 0 < member.size < 128 * 1024**2, 'Invalid CLI member')
            match = hashlib.sha256(archive.extractfile(member).read()).hexdigest() == digest(Path(cli))
            result['cli'] = 'matched' if match else 'different'
    return result


def mirror_env():
    env = os.environ.copy()
    config = Path(env.get('GTMUX_RELEASE_HOSTING_DIR', Path.home()/'.config/gtmux/release-hosting'))
    key = Path(env.get('GTMUX_RELEASE_SIGNING_KEY_FILE', config/'signing-private.pem'))
    require(key.is_file(), 'Mirror signing key unavailable')
    env['GTMUX_RELEASE_SIGNING_KEY_FILE'] = str(key)
    if not env.get('GTMUX_RELEASE_PUBLISH_TOKEN'):
        env['GTMUX_RELEASE_PUBLISH_TOKEN'] = (config/'publication-token').read_text().strip()
    require(len(env['GTMUX_RELEASE_PUBLISH_TOKEN']) >= 32, 'Missing publication token')
    require(output('openssl', 'pkey', '-in', key, '-passin', 'pass:', '-pubout') ==
            (ROOT/'internal/releasefeed/public.pem').read_text().strip(), 'Wrong mirror key')
    return env


def mirror(tag, archive):
    env = mirror_env()
    source = output('git', 'rev-parse', tag + '^{commit}')
    subprocess.run([sys.executable, 'scripts/publish-release-feed.py', '--version', tag,
                    '--source', source, '--installer-source', source, '--local-archive', archive],
                   env=env, check=True)


def guard(tag):
    head = current()
    require(head == output('git', 'rev-parse', tag + '^{commit}') and not output(
        'git', 'status', '--porcelain', '--untracked-files=no'), 'Clean exact product checkout required')
    unallocated(tag, head, head, before_build=True)


def hosted_state(head, tag):
    runs = gh(f'actions/workflows/release.yml/runs?head_sha={head}&event=push&per_page=100')['workflow_runs']
    run = next((r for r in runs if r['head_branch'] == tag), None)
    return run, reports.pages(gh, run['id'], 'jobs', 'filter=latest&') if run else []


def watch(tag, threshold, push):
    head = current()
    require(output('git', 'cat-file', '-t', tag) == 'tag' and
            output('git', 'rev-parse', tag + '^{commit}') == head, 'Check out the annotated product')
    if push:
        from delivery_source import validate_ci
        require(gh('git/ref/heads/main')['object']['sha'] == head, 'Tag current main only')
        validate_ci(head, gh(f'actions/workflows/ci.yml/runs?head_sha={head}&event=push&per_page=100')['workflow_runs'])
        from macos_release_source import validate_tag_notes
        validate_tag_notes(output('git', 'for-each-ref', '--format=%(contents)', 'refs/tags/' + tag))
        require(not output('git', 'status', '--porcelain', '--untracked-files=no'), 'Dirty release checkout')
        subprocess.run(['git', 'push', 'origin', 'refs/tags/' + tag], check=True)
    checked = False
    failures = 0
    for _ in range(180):
        try:
            run, jobs = hosted_state(head, tag)
        except (subprocess.CalledProcessError, json.JSONDecodeError):
            failures += 1
            if failures >= 3:
                raise
            time.sleep(30)
            continue
        failures = 0
        if run:
            app = next((j for j in jobs if j['name'] == APP), None)

            if app and not checked and queued(app, threshold):
                checked = True
                try:
                    preflight()
                except ValueError as exc:
                    print(exc, flush=True)
            if run['status'] == 'completed':
                if run['conclusion'] == 'success':
                    print('Hosted release complete')
                    return
                guard(tag)
                subprocess.run(['macapp/release.sh', tag], check=True)
                return
        time.sleep(30)
    raise ValueError('Watch timed out. Hosted work left untouched')


def delivery_report(tag, source, definition, run, job, ci, sha, installed, mirror_status='success'):
    jobs = reports.pages(gh, run, 'jobs', 'filter=latest&')
    rows = reports.delivery('Local Mac / 本机补偿', elapsed(job, 'completed_at'), mirror_status, installed)
    rows.insert(1, ['Reason', '补偿原因', 'No runner assigned / 执行器未分配'])
    report = dict(schema=1, tag=tag, source=source, definition=definition,
                  mac_sha256=sha, release_url=f'{reports.BASE}/actions/runs/{run}',
                  local=True, cli_run=run, tested_run=None, delivery=rows,
                  go_gate='Original CLI job / 见原 CLI 任务', ci=ci,
                  builds=[reports.job_record(j, run, source) for j in jobs])
    report['localBuild'] = reports.release_timing.mac_handoff(os.environ)
    prefix = f'delivery-{tag}-local-{run}-{mirror_status}'
    reports.publish(report, prefix, os.devnull)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['check', 'guard', 'verify', 'watch', 'push', 'mirror'])
    parser.add_argument('tag', nargs='?')
    parser.add_argument('--archive', type=Path)
    parser.add_argument('--threshold', type=int, default=300)
    args = parser.parse_args()
    if args.action == 'check':
        return preflight()
    require(TAG.fullmatch(args.tag or '') and args.threshold >= 0, 'Stable tag required')
    if args.action == 'guard':
        return guard(args.tag)
    if args.action in ('watch', 'push'):
        return watch(args.tag, args.threshold, args.action == 'push')
    require(args.archive and args.archive.is_file(), 'Original Mac ZIP required')
    if args.action == 'verify':
        return verify_zip(args.archive, args.tag)
    require(not output('git', 'status', '--porcelain', '--untracked-files=no'), 'Dirty release tools')
    mirror(args.tag, args.archive)


if __name__ == '__main__':
    try:
        main()
    except (ValueError, KeyError, OSError, subprocess.SubprocessError) as error:
        sys.exit('Local release stopped: ' + (str(error) if type(error) is ValueError else type(error).__name__))
