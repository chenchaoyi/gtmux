"""Synthetic CI and release evidence. No upload or live GitHub access."""
import io
import json
from pathlib import Path
import unittest
import subprocess
import zipfile
from unittest.mock import patch
import hashlib

from acceptance_cases import cases, record
import release_acceptance as report
from delivery_source import DeliveryError


class AcceptanceTests(unittest.TestCase):
    @staticmethod
    def at(second):
        return '2026-01-01T12:00:%02dZ' % second

    def measured(self, i, a, b, c, **kw):
        times = dict(created_at=self.at(a), started_at=self.at(b), completed_at=self.at(c), runner_id=42)
        return report.job_record({**self.jobs[0], 'id': i, **times, **kw}, 10, self.source)

    def test_XTM_001_parallel_and_retry(self):
        steps = [dict(number=i, name='Build', conclusion='success', started_at=self.at(a), completed_at=self.at(b))
                 for i, a, b in [(1, 3, 5), (2, 5, 14)]]
        ci = dict(attempt=2, cases={}, jobs=[self.measured(3, 30, 31, 39)], earlier_jobs=[
            self.measured(1, 1, 3, 15, steps=steps, run_attempt=1),
            self.measured(2, 1, 5, 11, conclusion='failure', run_attempt=1)])
        info = ci['timing'] = report.release_timing.summary(ci, self.at(0))
        self.assertEqual((info['elapsedSeconds'], info['jobSeconds'], info['retryJobSeconds']), (39, 26, 8))
        self.assertTrue(info['longestWait'].endswith('/job/2'))
        lines = '\n'.join(report.release_timing.markdown(ci))
        self.assertIn('/job/1#step:2:1', lines)
        self.assertNotIn('/job/1#step:1:1', lines)

    def test_XTM_002_missing_intervals(self):
        zero = self.measured(1, 1, 1, 1, steps=[dict(number=1, name='Test', conclusion='success',
                                                   started_at=self.at(0), completed_at=self.at(2))])
        self.assertEqual(zero['seconds'], 0)
        self.assertNotIn('seconds', zero['steps'][0])
        skipped = self.measured(2, 1, 2, 3, conclusion='skipped')
        bad = self.measured(3, 1, 4, 3)
        unknown = self.measured(4, 1, 2, 3, completed_at='private')
        for j in [bad, unknown, skipped]:
            self.assertNotIn('seconds', j)
        info = report.release_timing.summary(dict(attempt=1, jobs=[zero, skipped, bad, unknown],
                                                  earlier_jobs=[], cases={}), self.at(0))
        self.assertEqual((info['unknown'], info['jobSeconds'], info['elapsedSeconds']), (2, 0, None))

    def test_XTM_003_legacy_and_redaction(self):
        self.jobs[0].update(steps=[dict(name='Run private command', number=1, conclusion='success')])
        ci = self.collect()
        self.assertNotIn('private', json.dumps(ci))
        self.assertIsNone(ci.pop('timing')['elapsedSeconds'])
        self.assertEqual(report.release_timing.markdown(ci), [])
        self.assertNotIn('private command', report.html_report(dict(ci=ci)))

    def test_XTM_004_reused_and_skipped_cases(self):
        base = dict(self.jobs[1], runner_id=7, run_attempt=1, created_at=self.at(1),
                    started_at=self.at(2), completed_at=self.at(10))
        copy = dict(base, id=77, run_attempt=2, created_at=self.at(12))
        jobs, earlier = report.producing_jobs([copy], [base, copy], 10, self.source)
        rows = [dict(id='a', duration=90, result='skip'), dict(id='b', duration=12, result='pass')]
        ci = dict(jobs=[report.job_record(j, 10, self.source) for j in jobs], earlier_jobs=earlier,
                  attempt=2, cases={'mobile-e2e': rows})
        info = report.release_timing.summary(ci, self.at(0))
        self.assertEqual((info['jobSeconds'], info['retryJobSeconds'], info['slowCases']), (8, 0, ['b']))

    def test_XTM_005_timeline(self):
        waiting = self.measured(1, 0, 1, 5, runner_id=0, conclusion='cancelled')
        self.assertEqual(waiting['waitSeconds'], 5)
        self.assertNotIn('seconds', waiting)
        self.assertNotIn('Execution', str(report.release_timing.job_markdown(waiting)))
        self.assertIn(self.at(0), str(report.release_timing.job_markdown(waiting)))
        self.assertIn('timeline(', report.html_report(dict(ci=self.collect())))

    def test_XTM_006_local_ui(self):
        from release_timing import local_ios, phases
        waiting = self.measured(4, 0, 1, 2, runner_id=0, conclusion='cancelled', name=report.SUITES['mobile-e2e'])
        data = dict(source=self.source, ci=dict(jobs=[], earlier_jobs=[waiting]))
        events = [dict(time=self.at(i+4), slot=s, phase=p, model='private')
                  for i, (s, p) in enumerate((s, p) for s in ['iphone', 'ipad']
                                             for p in ['create', 'boot', 'appium', 'verified'])]
        receipt = dict(source=self.source, events=events, kind='mobile-e2e', origin='local',
                       fallbackJob=4, localStart=self.at(3), checkoutDirty=False)
        before = json.dumps(data)
        lane = local_ios(data, receipt)
        self.assertEqual(lane['after'], waiting['url'])
        self.assertEqual(lane['steps'][1]['name'], 'iphone/boot')
        self.assertNotIn('private', json.dumps(lane))
        self.assertEqual(json.dumps(data), before)
        self.assertFalse(phases([*events, dict(events[-1], phase='private')]))
        for change in [dict(source='x'), dict(fallbackJob=5), dict(localStart=self.at(1)),
                       dict(events=events[:-1]), dict(checkoutDirty=True), dict(origin='actions')]:
            with self.assertRaises(ValueError):
                local_ios(data, dict(receipt, **change))

    def test_XTM_007_mac_clock(self):
        from release_timing import mac_handoff
        env = dict(GTMUX_MAC_DECISION=self.at(1), GTMUX_MAC_BUILD_START=self.at(2), GTMUX_MAC_BUILD_END=self.at(7))
        row = mac_handoff(env)
        self.assertEqual((row['decision'], row['seconds']), (self.at(1), 5))
        self.assertIsNone(mac_handoff({}))
        self.assertIsNone(mac_handoff(dict(env, GTMUX_MAC_BUILD_END=self.at(0))))

    def test_REC_002_native(self):
        from native_acceptance import ruby_receipts
        from unittest.mock import Mock
        source = Mock()
        source.name = 'example.rb'
        source.read_text.return_value = '  def test_one\n  def test_two\n'
        complete = 'passed test_one\npassed test_two\n'
        self.assertEqual(ruby_receipts(source, complete),
                         [record(source.name, 'test_' + n, 'pass') for n in ('one', 'two')])
        for partial in ('', 'passed test_one', complete * 2, complete.replace('two', 'other')):
            with self.assertRaises(ValueError):
                ruby_receipts(source, partial)

    def test_DGE_002_native_go_evidence(self):
        import native_acceptance as native
        from release_test_map import suite, check_bindings

        self.assertEqual(suite('internal/ghostty/focus_test.go'), 'go')
        for path, title in (
            ('internal/ghostty/focus_darwin_test.go', 'TestFocusLiteralScriptParity'),
            ('internal/launchhost/app_darwin_test.go', 'TestMacBundleNamePreferenceAndFallback'),
        ):
            self.assertEqual(suite(path), 'native')
            self.assertIn(title, native.DARWIN_GO[path])
            package = 'github.com/chenchaoyi/gtmux/' + str(Path(path).parent)
            event = dict(Package=package, Test=title, Action='pass')
            passed = json.dumps(event)
            self.assertEqual(native.go_receipt(package, title, passed), record(Path(path).parent.name, title, 'pass'))
            for bad in ('', passed + '\n' + passed, json.dumps(dict(event, Action='skip')),
                        json.dumps(dict(event, Action='fail')), json.dumps(dict(event, Test='TestOther')),
                        json.dumps(dict(event, Package='other/' + Path(path).parent.name))):
                with self.assertRaises(ValueError):
                    native.go_receipt(package, title, bad)
            with self.assertRaisesRegex(ValueError, 'Unregistered Darwin'):
                check_bindings({path: {'cases': [dict(name='TestOther', line=1, id='test')]}}, {}, {})

    def test_REC_003_review(self):
        body = report.html_report(dict(ci=dict(review=dict(matches={'pass': 1, 'outside': 1},
            files=[dict(path='example', entries=[dict(id='old', alias='actual', ownerPos=2)])]))))
        for text in ('历史登记', '未执行', '重复登记', 'ownerPos', 'CI 日志', '"alias": "actual"'):
            self.assertIn(text, body)

    def test_SIR_001_simulator_install_read(self):
        import device_journeys as devices
        from unittest.mock import call
        timeout = subprocess.TimeoutExpired
        failed = subprocess.CalledProcessError
        for reads, error in [
            (['/app/gtmux.app'], None),
            ([timeout('read', 240), '/app/gtmux.app'], None),
            ([timeout('read', 240), timeout('read', 120)], timeout),
            ([failed(1, 'read')], failed),
            ([''], ValueError),
            ([timeout('read', 240), 'unexpected'], ValueError),
        ]:
            phases = []
            with self.subTest(reads=reads), patch.object(devices, 'command', side_effect=['', '', *reads]) as cmd:
                if error:
                    with self.assertRaises(error):
                        devices.prepare_simulator('device', 'fixture.app', phases.append)
                else:
                    devices.prepare_simulator('device', 'fixture.app', phases.append)
                query = ('xcrun', 'simctl', 'get_app_container', 'device', 'com.gtmux.app', 'app')
                self.assertEqual(cmd.call_args_list, [
                    call('xcrun', 'simctl', 'bootstatus', 'device', '-b', timeout=600, stderr=subprocess.STDOUT),
                    call('xcrun', 'simctl', 'install', 'device', 'fixture.app', timeout=900),
                    call(*query, timeout=240),
                ] + ([call(*query, timeout=120)] if len(reads) == 2 else []))
                self.assertEqual(phases.count('retry-verify-install'), len(reads) - 1)

    def test_VRJ_003_journeys_and_comparison(self):
        import device_journeys as devices
        from journey_review import compare, screenshots
        rows = []
        raw = b'\x89PNG\r\n\x1a\n' + b'fixture'
        buffer = io.BytesIO()
        with zipfile.ZipFile(buffer, 'w') as z:
            for key, (device, shot) in devices.required().items():
                name = shot + '.png'
                z.writestr(name, raw)
                rows.append(dict(id=key, result='pass', suite='fixture', test='fixture', device=device,
                                 capture=name, sha256=hashlib.sha256(raw).hexdigest(), duration=123,
                                 model='com.apple.CoreSimulator.SimDeviceType.fixture', sample='00'*768,
                                 runtime='com.apple.CoreSimulator.SimRuntime.fixture'))
        data = buffer.getvalue()
        artifact = dict(size=len(data), name='ios-journeys-2', expired=False,
                        digest='sha256:' + hashlib.sha256(data).hexdigest())
        ci = dict(jobs=[dict(name=report.SUITES['mobile-e2e'], result='success', attempt=2)], artifacts=[artifact],
                  cases={'mobile-e2e': rows}, review=dict(go=dict(status='measured', covered=4, total=5, packages={})))
        body = dict(self.body, kind='mobile-e2e', origin='actions', cases=rows)
        validate = lambda: report.validate_cases(body, self.source, 10, 2, 'mobile-e2e')
        images = screenshots(ci, validate(), lambda _: data)
        self.assertEqual(set(images), {shot + '.png' for _, shot in devices.required().values()})
        self.assertIn('photo-markup-drawn.png', images)
        before = json.loads(json.dumps(ci))
        before['review']['go']['covered'] = 3
        before['cases']['mobile-e2e'][0]['sample'] = 'ff'*768
        before['jobs'][0].update(start='2026-12-01T00:02:00Z', end='2026-12-01T00:04:30Z')
        before['earlier_jobs'] = [dict(name='retry', result='failure',
                                      start='2026-12-01T00:00:00Z', end='2026-12-01T00:01:00Z')]
        delta = compare(ci, before)
        self.assertEqual(delta['priorSeconds'], 270)
        self.assertEqual(delta['coverage'], 20)
        self.assertEqual(delta['visual'][rows[0]['capture']], 100)
        before['cases']['mobile-e2e'][0]['runtime'] += '2'
        self.assertNotIn(rows[0]['capture'], compare(ci, before)['visual'])
        with self.assertRaises(ValueError):
            screenshots(ci, rows, lambda _: data + b'wrong')
        for invalid in (rows[1:], rows+rows[:1], [dict(rows[0], result='skip')]+rows[1:]):
            body['cases'] = invalid
            with self.assertRaises(ValueError):
                validate()
        body.update(cases=rows, origin='local')
        with self.assertRaises(ValueError):
            validate()

    def setUp(self):
        self.source = 'a' * 40
        self.run = dict(head_sha=self.source, head_branch='main', event='push', run_number=2,
                        status='completed', conclusion='success', run_attempt=2, id=10)
        self.jobs = [dict(id=i, run_id=10, run_attempt=2, head_sha=self.source, name=name,
                          status='completed', conclusion=result, steps=[], runner_name='private')
                     for i, (name, result) in enumerate([('ci-required', 'success'), ('test', 'success'),
                                                       (report.SUITES['jest'], 'skipped')], 1)]
        self.jobs += [dict(self.jobs[2], id=idx, name=name) for idx, name in enumerate(
            sorted(set(report.SUITES.values()) - {'test', report.SUITES['jest']}), 4)]
        self.jobs[1]['steps'] = [dict(number=1, name='Export acceptance go', conclusion='success')]
        self.artifacts = [dict(id=1, name='acceptance-go-2', expired=False)]
        self.body = dict(kind='go', source=self.source, run=10, attempt=2,
                         cases=[record('pkg', 'TestExample', 'pass')])

    def api(self, route):
        if 'workflows/ci' in route:
            return dict(workflow_runs=[self.run])
        if '/artifacts?' in route:
            return dict(total_count=len(self.artifacts), artifacts=self.artifacts)
        jobs = self.jobs.copy()
        if 'filter=all' in route:
            jobs.append(dict(self.jobs[0], id=999, run_attempt=1, conclusion='failure'))
        page = int(route.split('page=')[-1])
        size = int(route.split('per_page=')[1].split('&')[0])
        return dict(total_count=len(jobs), jobs=jobs[(page-1)*size:page*size])

    def test_PJH_001_job_pages(self):
        from urllib.parse import parse_qs, urlsplit

        def collect(count, fault=None):
            expected = [dict(id=i+1) for i in range(count)]
            calls = []
            def api(route):
                query = parse_qs(urlsplit(route).query)
                self.assertEqual(query['filter'], ['all'])
                size = int(query['per_page'][0])
                page = int(query['page'][0])
                self.assertTrue(0 < size <= 20)
                calls.append(page)
                batch = expected[(page-1)*size:page*size]
                if fault == 'duplicate' and page == 2:
                    batch[0] = expected[0]
                if (fault == 'short' and page == 2) or (fault == 'last' and page == 7):
                    batch.pop()
                return dict(total_count=40 if fault == 'total' and page == 2 else count, jobs=batch)
            rows = report.pages(api, 10, 'jobs', 'filter=all&')
            self.assertEqual(rows, expected)
            self.assertEqual(calls, list(range(1, max(1, (count + 19) // 20) + 1)))

        for n in [0, 20, 40, 126]:
            collect(n)
        for fault in ['total', 'short', 'duplicate', 'last']:
            with self.subTest(fault=fault), self.assertRaises(ValueError):
                collect(126, fault)

    def collect(self):
        return report.collect(self.source, self.api, lambda *_: self.body)

    def test_RRC_001_carried_job_uses_original_archive(self):
        self.run['run_attempt'] = 3
        current = self.jobs[1]
        current.update(runner_id=7, run_attempt=3, created_at='2026-01-03T12:00:00Z',
                       started_at='2026-01-01T12:00:01Z', completed_at='2026-01-01T12:00:08Z')
        original = dict(current, id=501, run_attempt=1, created_at='2026-01-01T12:00:00Z')
        copy = dict(current, id=502, run_attempt=2, created_at='2026-01-02T12:00:00Z')
        self.body['attempt'] = 1
        self.artifacts[0]['name'] = 'acceptance-go-1'

        def api(route):
            response = self.api(route)
            if 'filter=all' in route:
                response['jobs'].extend([original, copy])
                response['total_count'] += 2
            return response

        result = report.collect(self.source, api, lambda *_: self.body)
        self.assertEqual(result['jobs'][1]['attempt'], 1)
        self.assertTrue(result['jobs'][1]['url'].endswith('/job/501'))
        self.assertEqual([j['result'] for j in result['earlier_jobs']], ['failure'])
        self.assertEqual(result['cases']['go'][0]['result'], 'pass')

    def test_RRC_002_do_not_guess_reused_evidence(self):
        current = dict(self.jobs[1], runner_id=7, created_at='2026-01-02T12:00:00Z',
                       started_at='2026-01-01T12:00:01Z', completed_at='2026-01-01T12:00:08Z')
        original = dict(current, id=501, run_attempt=1, created_at='2026-01-01T12:00:00Z')
        for changes in [dict(started_at='2026-01-01T12:00:02Z'), dict(runner_id=8), dict(run_id=30),
                        dict(head_sha='b'*40), dict(steps=[]), dict(conclusion='failure')]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                report.producing_jobs([current], [dict(original, **changes)], 10, self.source)
        with self.assertRaises(ValueError):
            report.producing_jobs([current], [original, dict(original, id=502)], 10, self.source)
        fresh = dict(current, created_at='2026-01-01T12:00:00Z')
        selected, prior = report.producing_jobs([fresh], [original, fresh], 10, self.source)
        self.assertEqual((selected, prior), ([fresh], [original]))

    def test_RAE_001_exact(self):
        self.jobs.extend(dict(self.jobs[0], name='other', id=i) for i in range(200, 301))
        result = self.collect()
        self.assertEqual(len(result['jobs']), len(self.jobs))
        self.assertEqual(result['jobs'][2]['result'], 'skipped')
        self.assertEqual(result['earlier_jobs'][0]['result'], 'failure')
        self.assertNotIn('private', json.dumps(result))
        self.run.update(conclusion='failure')
        with self.assertRaises(DeliveryError):
            self.collect()

    def test_RAE_002_fail_closed(self):
        for target, key, value in [(self.body, 'source', 'c'*40), (self.body, 'attempt', 1),
                                   (self.body, 'cases', []), (self.jobs[1], 'run_id', 30),
                                   (self.jobs[0], 'status', 'queued'), (self.jobs[0], 'name', 'other')]:
            with patch.dict(target, {key: value}), self.assertRaises(ValueError):
                self.collect()
        data = io.BytesIO()
        with zipfile.ZipFile(data, 'w') as archive:
            archive.writestr('go.json', json.dumps(self.body))
        artifact = dict(id=5, expired=False, size_in_bytes=len(data.getvalue()),
                        digest='sha256:' + hashlib.sha256(data.getvalue()).hexdigest())
        with patch.object(report.subprocess, 'check_output', return_value=data.getvalue()):
            self.assertEqual(report.download(artifact, 'go'), self.body)
            with self.assertRaises(ValueError):
                report.download(dict(artifact, digest='invalid'), 'go')
        self.artifacts.clear()
        with self.assertRaises(ValueError):
            self.collect()

    def test_RAE_003_outputs(self):
        samples = {
            'go': '{"Package":"a/b","Test":"TestRead/private","Action":"skip","Output":"private"}',
            'web': 'ok 3 - small # SKIP private',
            'jest': '{"testResults":[{"name":"/private/example.ts","assertionResults":[{"fullName":"ok","status":"pending"}]}]}',
            'android': '<testsuite><testcase name="ok"><skipped/>private</testcase></testsuite>',
            'swift': "Test Case '-[Example.Class testSkip]' skipped (0.01 seconds).",
        }
        for kind, data in samples.items():
            rows = [record(*row) for row in cases(kind, io.StringIO(data))]
            self.assertEqual([row['result'] for row in rows], ['skip'])
            self.assertNotIn('private', json.dumps(rows))
        label = 'testLongMethodNameRemainsIdentifiableInTheReport'
        self.assertEqual(record('unit', label, 'skip')['test'], label)
        self.assertNotIn('secret', json.dumps(record('unit', 'secret=123', 'pass')))

    def test_RAE_005_reused_run(self):
        from macos_release_source import resolve_go_gate
        for status in ('success', 'skipped'):
            with self.subTest(status=status):
                proof = {}
                def api(route):
                    if 'workflows/' in route:
                        return {'workflow_runs': [self.run]}
                    self.assertIn('/runs/10/jobs', route)
                    return {'jobs': [dict(self.jobs[1], conclusion=status)]}
                gate = resolve_go_gate(self.source, api=api, git_runner=lambda *_a, **_kw: subprocess.CompletedProcess([], 0),
                                       evidence=proof)
                self.assertEqual((gate, proof), ('fast', {'tested_run': '10'}) if status == 'success' else ('full', {}))

    def test_RAE_004_assets(self):
        root = Path(__file__).resolve().parents[1]
        workflow = (root/'.github/workflows/release.yml').read_text()
        publish, mirror = workflow.split('\n  mirror:\n')
        self.assertIn('python3 scripts/release_acceptance.py', publish.split('\n  app-publish:\n')[1])
        self.assertIn("needs.app-publish.result == 'success'", mirror)
        ci = (root/'.github/workflows/ci.yml').read_text()
        for kind in report.SUITES:
            self.assertIn('name: Export acceptance ' + kind + '\n', ci)
        assets = []
        def upload(args, check):
            self.assertTrue(check)
            self.assertNotIn('--clobber', args)
            for path in map(Path, args[4:7]):
                self.assertIn('acceptance-v1.2.3-11-2.', path.name)
                self.assertNotIn('private', path.read_text())
                assets.append(dict(name=path.name, digest='sha256:'+hashlib.sha256(path.read_bytes()).hexdigest()))
        env = dict(PRODUCT_TAG='v1.2.3', PRODUCT_SOURCE=self.source, GITHUB_SHA=self.source,
                   GITHUB_REPOSITORY=report.REPO, GITHUB_RUN_ID='11', GITHUB_RUN_ATTEMPT='2',
                   DEFINITION=self.source, MAC_SHA='c'*64, GO_GATE='fast', TESTED_RUN='10',
                   CLI_RUN='', GITHUB_STEP_SUMMARY='/dev/null')
        with patch.object(report, 'collect', return_value=self.collect()), \
                patch.object(report, 'gh', side_effect=[dict(total_count=0, jobs=[]), dict(assets=assets)]), \
                patch.object(report.subprocess, 'run', side_effect=upload):
            report.main(env)
        self.assertEqual(len(assets), 3)
        with patch.object(report, 'collect', return_value=self.collect()), \
                patch.object(report, 'gh', return_value=dict(total_count=0, jobs=[])), \
                patch.object(report, 'publish') as publish:
            report.main(dict(env, INCOMPLETE_MAC='cancelled', MAC_SHA=''))
            partial, prefix, _ = publish.call_args.args
            self.assertTrue(prefix.startswith('incomplete-'))
            self.assertIn('cancelled', partial['notice'])
            self.assertIsNone(partial['mac_sha256'])
        self.assertNotIn('</script><b>', report.html_report({'title': '</script><b>'}))
        self.assertIn('release_acceptance.py --local "$TAG" "$SHA"', (root/'macapp/release.sh').read_text())
        with patch.object(report.subprocess, 'check_output', side_effect=[self.source, '']), \
                patch.object(report, 'recovery', return_value={'source': 'b'*40}), \
                self.assertRaises(ValueError):
            report.local('v1.2.3')
