"""Verify synthetic captures and compare only like-for-like release receipts."""
import base64
from datetime import datetime
import hashlib
import io
import json
import re
import subprocess
import zipfile

from device_journeys import required
from macos_release_source import REPO, TAG, gh, require


def screenshots(ci, rows, fetch):
    job, = [j for j in ci['jobs'] if j['name'] == 'iOS app and extensions compile (unsigned)'
            and j['result'] == 'success']
    name = 'ios-journeys-' + str(job['attempt'])
    archive, = [a for a in ci['artifacts'] if a['name'] == name and not a['expired']]
    require(0 < archive['size'] <= 64_000_000, 'Invalid iOS screenshot archive')
    data = fetch(archive)
    require('sha256:' + hashlib.sha256(data).hexdigest() == archive['digest'], 'Wrong iOS archive')
    expected = required()
    shots = {r['capture']: r['sha256'] for r in rows if r['id'] in expected}
    require(len(shots) == len(expected), 'Missing screenshot')
    images = {}
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        require(sorted(z.namelist()) == sorted(shots) and
                all(0 < f.file_size < 8_000_000 for f in z.infolist()), 'Unexpected capture')
        for key, digest in shots.items():
            image = z.read(key)
            require(image.startswith(b'\x89PNG\r\n\x1a\n') and hashlib.sha256(image).hexdigest() == digest,
                    'Capture mismatch')
            images[key] = base64.b64encode(image).decode('ascii')
    return images


def previous(tag):
    require(TAG.fullmatch(tag), 'Invalid tag')
    source = subprocess.check_output(['git', 'rev-parse', tag + '^{commit}'], text=True).strip()
    assets = gh('releases/tags/' + tag)['assets']
    asset, = [a for a in assets if re.fullmatch('acceptance-' + re.escape(tag) + r'-[0-9]+-[0-9]+\.json', a['name'])]
    require(0 < asset['size'] < 64_000_000, 'Baseline too large')
    data = subprocess.check_output(['gh', 'release', 'download', tag, '--repo', REPO,
                                    '--pattern', asset['name'], '--output', '-'], timeout=60)
    require('sha256:' + hashlib.sha256(data).hexdigest() == asset['digest'], 'Wrong baseline digest')
    report = json.loads(data)
    require(report['tag'] == tag and report['source'] == source and report['schema'] == 1,
            'Wrong baseline revision')
    return report['ci']


def wall_seconds(ci):
    spans = [(datetime.fromisoformat(j['start'].replace('Z', '+00:00')),
              datetime.fromisoformat(j['end'].replace('Z', '+00:00')))
             for j in ci.get('jobs', []) + ci.get('earlier_jobs', [])
             if j.get('start') and j.get('end') and j.get('result') != 'skipped']
    if spans:
        return int((max(b for _, b in spans) - min(a for a, _ in spans)).total_seconds())


def compare(ci, older):
    def rate(value):
        return 100 * value['covered'] / value['total']

    def retries(data):
        failed = {j['name'] for j in data.get('earlier_jobs', []) if j['result'] in ('failure', 'timed_out')}
        return len({j['name'] for j in data['jobs'] if j['result'] == 'success'} & failed)

    result = dict(recovered=retries(ci), visual={}, packages={})
    if not older:
        return result
    result['priorRecovered'] = retries(older)
    result['priorSeconds'] = wall_seconds(older)
    go, old = (item['review']['go'] for item in (ci, older))
    if go.get('status') == old.get('status') == 'measured':
        result['coverage'] = round(rate(go) - rate(old), 2)
        for key, values in go['packages'].items():
            before = old['packages'].get(key)
            if before and before['total'] and values['total']:
                result['packages'][key] = round(rate(values) - rate(before), 2)
    for row in ci['cases'].get('mobile-e2e', []):
        prior = [r for r in older['cases'].get('mobile-e2e', [])
                 if r['id'] == row['id'] and r.get('device') == row['device']
                 and r.get('capture') == row.get('capture') and r.get('runtime') == row.get('runtime')
                 and r.get('model') == row.get('model') and r['result'] == 'pass']
        if len(prior) == 1 and row.get('sample') and row.get('runtime') and row.get('model'):
            a, b = bytes.fromhex(row['sample']), bytes.fromhex(prior[0].get('sample', ''))
            if len(a) == len(b) == 768:
                result['visual'][row['capture']] = round(100 * sum(abs(i-j) for i, j in zip(a, b)) / (768*255), 2)
    return result


def trend(ci):
    try:
        return compare(ci, previous(ci['review']['baseline']))
    except (ValueError, TypeError, KeyError, OSError, RuntimeError, AttributeError,
            subprocess.SubprocessError, ZeroDivisionError):
        return compare(ci, None)
