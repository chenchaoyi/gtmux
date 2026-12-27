"""Reconcile bounded runner results without evaluating product code or test names."""
import ast
import hashlib
import io
import json
import re
import subprocess
import zipfile

from android_ci_results import DEVICES, PARTS, lane
from macos_release_source import require


ANDROID_RUNNER = 'mobileapp/e2e/android/run.cjs'


def android_shard(data, artifact, expected, names):
    require(len(data) <= 2_000_000 and
            artifact['digest'] == 'sha256:' + hashlib.sha256(data).hexdigest(), 'Wrong Android archive')
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        require(sorted(z.namelist()) == ['APK.json', 'LANE.json', 'RESULTS.json']
                and all(i.file_size < 1_000_000 for i in z.infolist()), 'Invalid Android archive')
        require(json.loads(z.read('LANE.json')) == expected, 'Wrong Android lane')
        apk = json.loads(z.read('APK.json'))
        result = json.loads(z.read('RESULTS.json'))
    require(apk['file'] == 'app-qa.apk' and 0 < apk['bytes'] <= 256 * 1024**2
            and re.fullmatch('[0-9a-f]{64}', apk['sha256']), 'Invalid APK')
    selected = result['selection']
    require(result['schema'] == 2 and result['package'] == 'com.gtmux.app.qa'
            and result['first_automation_failure'] is None and selected
            and all(type(i) is int and 1 <= i <= len(names) for i in selected)
            and len(set(selected)) == len(selected), 'Invalid selection')
    rows = result['results']
    require(len(rows) == len(names) and {r['name'] for r in rows} == set(names), 'Incomplete lane')
    for row in rows:
        number = names.index(row['name']) + 1
        wanted = 'passed' if number in selected else 'not-run'
        require(row['status'] == wanted and 'blocked_by' not in row, 'Invalid case outcome')
    return apk, set(selected)


def android_devices(source, ci, fetch, lines):
    # The aggregate job verifies group boundaries and the native APK. Verify each
    # selected attempt again before showing individual outcomes from its receipts.
    names = re.findall(r"""await check\(['"](\d+-[a-z0-9-]+)['"]""", '\n'.join(lines))
    result = {}
    for device in DEVICES:
        jobs = [j for j in ci['jobs'] if j['name'] == f'Android {device} emulator flows']
        state = result[device] = {'status': 'unavailable'}
        if len(jobs) != 1 or jobs[0]['result'] != 'success':
            continue
        try:
            require(names and [int(n.split('-')[0]) for n in names] == list(range(1, len(names)+1)),
                    'Missing Android declarations')
            shards, covered, package = [], set(), None
            for part in PARTS:
                title = f'Android {device} emulator shard {part}'
                job, = [j for j in ci['jobs'] if j['name'] == title and j['result'] == 'success']
                attempt = job['attempt']
                name = f"android-emulator-coverage-{device}-{part}-{ci['run']}-{attempt}"
                artifact, = [a for a in ci['artifacts'] if a['name'] == name and not a['expired']]
                require(artifact.get('size', 0) <= 2_000_000, 'Oversized receipt')
                apk, ids = android_shard(fetch(artifact), artifact,
                                         lane(source, ci['run'], attempt, device, part), names)
                require(not covered.intersection(ids) and (package is None or package == apk),
                        'Inconsistent shards')
                package = apk
                covered.update(ids)
                shards.append(dict(part=part, attempt=attempt, cases=sorted(ids), job=job['url']))
            require(len(covered) == len(names), 'Missing cases')
            state.update(status='verified', shards=shards, names=names, apk=package['sha256'])
        except (KeyError, ValueError, TypeError, OSError, subprocess.SubprocessError,
                zipfile.BadZipFile, RuntimeError, AttributeError):
            state['status'] = 'unverified'
    if len({s.get('apk') for s in result.values() if s['status'] == 'verified'}) > 1:
        return {device: dict(status='unverified') for device in DEVICES}
    return result


def go_parent(lines, line):
    if not 0 < line <= len(lines) or not re.search(r'\bt\.Run\(', lines[line-1]):
        return None
    for text in reversed(lines[:line]):
        if text.startswith(('}', 'func ')):
            match = re.match(r'func (Test\w+)\(', text)
            return match[1] if match else None
    return None


def literal_titles(lines, case):
    """Expand a single primitive Jest placeholder only. Never execute JS."""
    if not 0 < case['line'] <= len(lines):
        return []
    line = lines[case['line']-1]
    match = re.search(r"""\b(?:test|it)\.each\((\[[^\[\]]+\])\)\(\s*(['"])(.+?)\2\s*,""", line)
    name = case['name']
    if not match or match[3] != name or name.count('%') != 1 or '%s' not in name:
        return []
    if not all(re.fullmatch(r"""(?:-?\d+|'[\w .-]+'|"[\w .-]+")""", v.strip())
               for v in match[1][1:-1].split(',')):
        return []
    try:
        values = ast.literal_eval(match[1])
    except (ValueError, SyntaxError):
        return []
    return [name.replace('%s', str(value)) for value in values]
