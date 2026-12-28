"""Negative boundaries for release evidence. Synthetic payloads only."""
import hashlib
import io
import json
import unittest
import zipfile

from acceptance_cases import record
from android_ci_results import lane
from release_test_map import inventory, summary
from runner_evidence import ANDROID_RUNNER, android_devices


class RunnerEvidenceTests(unittest.TestCase):
    def test_VRJ_002_immediate_subtest_outcomes(self):
        path = 'internal/a/a_test.go'
        lines = ['func TestParent(t *testing.T) {', ' t.Run(k, fn)', '}']
        files = {path: dict(layer='L1', cases=[dict(id='s', line=2, name='dynamic', kind='subtest', dynamic=True)])}
        rows = [record('a', 'TestParent', 'pass'), dict(record('a', 'TestParent/x', 'pass'), depth=1)]
        def read():
            return inventory(files, {}, {}, {'go': rows}, {path: lines})['files'][0]['entries'][0]['status']
        self.assertEqual(read(), 'pass')
        rows.append(dict(record('a', 'TestParent/y', 'skip'), depth=1))
        self.assertEqual(read(), 'skip')
        rows[-1]['depth'] = 2
        self.assertEqual(read(), 'unknown')

    def test_RRE_001_go_context(self):
        path = 'internal/a/a_test.go'
        lines = ['func TestParent(t *testing.T) {', ' t.Run(k, fn)', ' t.Run(v, fn)', '}']
        cases = [dict(id=str(i), name='[dynamic subtest]', kind='subtest', dynamic=True, line=i)
                 for i in (2, 3)]
        files = {path: dict(layer='L1', cases=cases)}
        rows = [record('a', 'TestParent', 'pass')]
        lookup = lambda: inventory(files, {}, {}, {'go': rows}, {path: lines})['files'][0]['entries']
        self.assertNotIn('related', lookup()[0])
        rows.append(record('a', 'TestParent/item', 'skip'))
        for entry in lookup():
            self.assertEqual((entry['status'], entry['related']), ('unknown', [2]))
        rows.append(rows[0])
        self.assertNotIn('related', lookup()[0])

    def test_RRE_002_expansion(self):
        path = 'mobileapp/src/a.test.ts'
        case = dict(id='J', line=1, name='value %s', dynamic=True)
        files = {path: dict(layer='L1', cases=[case])}
        lines = {path: ["test.each([1,2])('value %s', fn)"]}
        rows = [record('a.test.ts', 'value 1', 'pass')]
        def entry():
            return inventory(files, {}, {}, {'jest': rows}, lines)['files'][0]['entries'][0]
        self.assertEqual(entry()['reason'], 'absent')
        rows.append(record('a.test.ts', 'value 2', 'skip'))
        self.assertEqual(entry()['status'], 'skip')
        rows[1]['result'] = 'pass'
        self.assertEqual(entry()['instances'], [1, 2])
        rows.append(rows[1])
        self.assertEqual(entry()['reason'], 'ambiguous')
        lines[path] = ["test.each([1,other()])('value %s', fn)"]
        self.assertEqual(entry()['reason'], 'dynamic')

    def setUp(self):
        self.source = 'a' * 40
        self.names = ['01-start', '02-finish']
        self.lines = ["await check('" + name + "', fn)" for name in self.names]
        self.ci = dict(run=17, jobs=[dict(name='Android phone emulator flows', result='success')],
                       artifacts=[])
        self.data = {}
        for part in (1, 2):
            title = f'Android phone emulator shard {part}'
            self.ci['jobs'].append(dict(name=title, result='success', attempt=part, url='job'))
            name = f'android-emulator-coverage-phone-{part}-17-{part}'
            buf = io.BytesIO()
            rows = [dict(name=n, status='passed' if part == i else 'not-run')
                    for i, n in enumerate(self.names, 1)]
            with zipfile.ZipFile(buf, 'w') as z:
                z.writestr('APK.json', json.dumps(dict(file='app-qa.apk', bytes=18, sha256='b'*64)))
                z.writestr('LANE.json', json.dumps(lane(self.source, 17, part, 'phone', part)))
                z.writestr('RESULTS.json', json.dumps(dict(schema=2, package='com.gtmux.app.qa',
                           first_automation_failure=None, selection=[part], results=rows)))
            self.data[name] = buf.getvalue()
            digest = 'sha256:' + hashlib.sha256(buf.getvalue()).hexdigest()
            self.ci['artifacts'].append(dict(name=name, digest=digest, expired=False))

    def devices(self):
        return android_devices(self.source, self.ci, lambda a: self.data[a['name']], self.lines)

    def test_RRE_003_receipts(self):
        self.assertEqual(self.devices()['phone']['status'], 'verified')
        self.ci['jobs'][1]['attempt'] = 2
        self.assertEqual(self.devices()['phone']['status'], 'unverified')
        self.ci['jobs'][1]['attempt'] = 1
        self.source = 'c' * 40
        self.assertEqual(self.devices()['phone']['status'], 'unverified')
        self.source = 'a' * 40
        self.ci['artifacts'][0]['digest'] = 'sha256:' + '0'*64
        self.assertEqual(self.devices()['phone']['status'], 'unverified')
        self.ci['artifacts'].clear()
        self.assertEqual(self.devices()['phone']['status'], 'unverified')

    def test_RRE_004_platform(self):
        devices = self.devices()
        self.assertEqual(devices['tablet']['status'], 'unavailable')
        case = dict(id='one', line=1, name=self.names[0], kind='check')
        files = {ANDROID_RUNNER: dict(layer='L4', cases=[case])}
        data = inventory(files, {}, {}, {}, devices=devices)
        self.assertEqual(data['matches'], {'unknown': 1})
        text = '\n'.join(summary(dict(data, devices=devices, go={}, baseline=None)))
        self.assertIn('verified · 2', text)
        self.assertIn('unavailable · 0', text)
