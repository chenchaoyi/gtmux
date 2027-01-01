"""Release maps use synthetic source indexes and archives only."""
import hashlib
import io
import os
import subprocess
import tempfile
import unittest
import zipfile

from acceptance_cases import record
import release_test_map as mapping
import release_acceptance as report


class ReleaseMapTests(unittest.TestCase):
    def test_REB_001_helper_requires_support_binding(self):
        path = 'scripts/test_design.py'
        helper = dict(id='helper', name='def review_errors(', line=1, kind='reviewed-selector')
        test = dict(id='case', name='test_review_decisions', line=1, kind='reviewed-selector')
        files = {path: dict(cases=[helper]), 'scripts/test_design_test.py': dict(cases=[test])}
        lines = {path: ['def review_errors(body):']}
        with self.assertRaisesRegex(ValueError, 'Unbound helper'):
            mapping.check_bindings(files, lines, {})
        legacy = {'helper': ['support', record(path, helper['name'], 'pass')['id']]}
        mapping.check_bindings(files, lines, {}, legacy)
        helper['name'] = 'def unrelated('
        with self.assertRaisesRegex(ValueError, 'Unbound helper'):
            mapping.check_bindings(files, lines, {}, legacy)

    def test_REB_002_last_shipped_baseline(self):
        with tempfile.TemporaryDirectory() as tmp:
            def git(*args):
                subprocess.run(['git', '-C', tmp, '-c', 'user.name=Test', '-c', 'user.email=test@example.org',
                                '-c', 'commit.gpgSign=false', '-c', 'tag.gpgSign=false', *args], check=True)

            git('init', '-q')
            for version in ('v1.0.274', 'v1.0.275', 'v1.0.276'):
                git('commit', '-q', '--allow-empty', '-m', version)
                git('tag', version)
            git('commit', '-q', '--allow-empty', '-m', 'next')
            previous = os.getcwd()
            try:
                os.chdir(tmp)
                self.assertEqual(mapping.prior_tag('v1.0.276'), 'v1.0.274')
                self.assertEqual(mapping.prior_tag('HEAD'), 'v1.0.276')
            finally:
                os.chdir(previous)

    def test_moved_table_binding(self):
        path = 'internal/unit/file_test.go'
        case = dict(id='entry', line=1, name='[dynamic subtest]', kind='subtest',
                    dynamic=True, goParent='TestTable')
        files = {path: dict(layer='L1', cases=[case])}
        site = ' t.Run(c.name, func(t *testing.T) {})'
        lines = ['func TestOther(t *testing.T) {', site, '}',
                 'func TestTable(t *testing.T) {', ' // moved', site, '}']
        mapping.check_bindings(files, {path: lines}, {})
        self.assertEqual(mapping.binding(case, lines)['line'], 6)
        for invalid in (lines[:-1] + [site, '}'], [s.replace('TestTable', 'TestRenamed') for s in lines]):
            with self.assertRaises(ValueError):
                mapping.check_bindings(files, {path: invalid}, {})
        parent = record('unit', 'TestTable', 'pass')
        child = dict(record('unit', 'TestTable/ok', 'pass'), test='TestTable', depth=1)
        def check(rows):
            return mapping.inventory(files, {}, {}, {'go': rows}, {path: lines}, legacy={'other': ('dynamic', '')})
        self.assertEqual(check([parent, child])['matches'], {'pass': 1})
        self.assertTrue(check([parent])['blocking'])

    def test_reviewed_setup_only(self):
        for path, name, line in [('scripts/ci.py', 'STORE_CAPTURES', 'STORE_CAPTURES = {'),
                                 ('mobileapp/e2e/__tests__/appstore-shots.test.ts', 'quota',
                                  'await driver.$("quota").waitForDisplayed({timeout: 10});')]:
            setup = dict(id='setup', line=1, name=name, kind='reviewed-selector', supportLine=line)
            executable = dict(id='test', line=1, name='actual', kind='reviewed-selector')
            files = {path: dict(layer='G', cases=[setup, executable])}
            lines = ['test("actual", action)', line]
            result = mapping.inventory(files, {}, {}, {}, {path: lines})
            self.assertEqual(result['matches']['support'], 1)
            self.assertNotIn('pass', result['matches'])
            with self.assertRaises(ValueError):
                mapping.check_bindings(files, {path: lines[:1]}, {})
            with self.assertRaises(ValueError):
                mapping.binding(dict(executable, supportLine=lines[0]), lines)

    def test_REC_001_reconcile(self):
        path = 'tests/web/example.test.cjs'
        row = record('browser', 'alpha 320', 'pass')
        names = ['alpha', 'duplicate', 'obsolete']
        src = {path: dict(layer='L4', cases=[dict(id=n, name=n, line=1) for n in names])}
        legacy = {n: ['dynamic', record(path, n, 'pass')['id']] for n in names}
        rules = dict(alpha=dict(line=1, anchor=hashlib.sha256(b'alpha').hexdigest()[:20],
                                ids=[row['id']]), duplicate=dict(alias='alpha'), obsolete=dict(scope='removed'))
        def check(rows, text='alpha'):
            return mapping.inventory(src, {}, {}, {'browser': rows}, {path: [text]},
                                     legacy=legacy, rules=rules)
        result = check([row])
        self.assertEqual(result['matches'], {'pass': 1, 'alias': 1, 'retired': 1})
        self.assertEqual(result['files'][0]['entries'][1]['ownerPos'], 1)
        self.assertFalse(result['blocking'])
        for invalid in (check([]), check([row, row]), check([row], 'beta')):
            self.assertTrue(invalid['blocking'])
            self.assertNotIn('pass', invalid['matches'])
        rules = {}
        path = 'mobileapp/e2e/diagnostics/example.test.ts'
        src = {path: dict(layer='L4', cases=[dict(id='alpha', name='alpha', line=1)])}
        legacy = {'alpha': ['device', record(path, 'alpha', 'pass')['id']]}
        self.assertEqual(check([])['matches'], dict(outside=1))

    def test_VRJ_002_legacy_is_bound_to_source(self):
        path = 'mobileapp/src/x.test.ts'
        name = 'fresh'
        src = {path: dict(layer='L1', cases=[dict(id='a', line=1, name=name)])}
        debt = {'a': ['absent', record(path, name, 'pass')['id']]}
        def result(rows):
            return mapping.inventory(src, {}, {}, {'jest': rows}, legacy=debt)
        self.assertEqual(result([])['blocking'], [])
        src[path]['cases'][0]['name'] = 'replacement'
        self.assertEqual(result([])['blocking'], [path+'#a'])
        row = record('x.test.ts', 'replacement', 'pass')
        self.assertEqual(result([row])['blocking'], [])
        self.assertTrue(result([row, row])['blocking'])
        with self.assertRaises(ValueError):
            mapping.enforce(dict(result([]), baseline='v1.0.0', missingCore=[]))

        # A renamed declaration may still share its line with the legacy title.
        src[path]['cases'] = [dict(id='a', line=1, name=name), dict(id='b', line=1, name='fresh case')]
        lines = {path: ["it('fresh case', () => {})"]}
        def check(rows):
            return mapping.inventory(src, {}, {}, {'jest': rows}, lines, legacy=debt)
        for field, source in [('declaration', path), ('location', 'x.test.ts')]:
            row = record('x.test.ts', 'suite fresh case', 'pass')
            row[field] = record(source, '1', 'pass')['id']
            data = check([row])
            self.assertEqual(data['blocking'], [])
            self.assertEqual([e['status'] for e in data['files'][0]['entries']], ['unknown', 'pass'])
            self.assertEqual(check([row, row])['blocking'], [path+'#b'])
            self.assertEqual(check([])['blocking'], [path+'#b'])
        lines[path] = ["it('other', () => {})"]
        self.assertEqual(check([row])['blocking'], [path+'#b'])

    def test_RTM_001_inventory(self):
        path = 'internal/hq/example_test.go'
        old = dict(layer='L1', planned_files=[path], description='Property-based test')
        plans = {'PBT-001': old, 'AAA-002': dict(old, description='Changed'), 'BBB-003': old}
        before = {'PBT-001': old, 'AAA-002': old, 'CCC-004': old}
        names = ['TestPBT001', 'TestDuplicated', 'TestSkipped', 'TestMissing']
        entries = [dict(line=i, name=n, id=str(i), design='PBT-001,AAA-002')
                   for i, n in enumerate(names, 1)]
        files = {path: dict(layer='L1', cases=entries), 'scripts/a.py': dict(layer='G', cases=[])}
        rows = [record('hq', names[i], 'skip' if i == 2 else 'pass') for i in [0, 1, 1, 2]]
        data = mapping.inventory(files, plans, before, {'go': rows})
        self.assertEqual(data['changes'], dict(new=1, retained=1, changed=1))
        self.assertEqual(data['removed'], ['CCC-004'])
        self.assertEqual(data['matches'], {'pass': 1, 'skip': 1, 'unknown': 2})
        self.assertEqual(data['gaps'], {'ambiguous': 1, 'absent': 1})
        self.assertEqual(len(data['files']), 2)
        self.assertEqual(data['files'][0]['entries'][0]['refs'], ['PBT-001'])
        self.assertEqual(mapping.inventory(files, plans, None, {})['changes'], {'unknown': 3})

    def test_RTM_002_statements(self):
        a = b'github.com/chenchaoyi/gtmux/internal/hq/a.go:2.1,3.2 '
        b = b'github.com/chenchaoyi/gtmux/internal/server/b.go:1.1,2.2 '
        body = b'mode: atomic\n' + a + b'9 0\n' + a + b'9 2\n' + b + b'1 0\n'
        g = mapping.profile(body)
        self.assertEqual((g['covered'], g['total']), (9, 10))
        self.assertEqual(g['packages']['internal/server']['covered'], 0)
        for bad in [b'', b'mode: atomic\n', body + a + b'8 1\n', body + b'/tmp/example.go:2.1,3.2 1 1']:
            with self.assertRaises(ValueError):
                mapping.profile(bad)

    def test_RTM_003_attempt(self):
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, 'w') as z:
            z.writestr('coverage.out', 'mode: atomic\ngithub.com/chenchaoyi/gtmux/internal/hq/a.go:2.1,3.2 1 1\n')
        data = buf.getvalue()
        archive = dict(name='go-coverage-2', digest='sha256:' + hashlib.sha256(data).hexdigest(), expired=False)
        ci = dict(jobs=[dict(name='test', attempt=2, result='success')], attempt=3,
                  artifacts=[dict(archive, name='go-coverage-1')])
        self.assertEqual(mapping.coverage(ci, lambda _: self.fail())['status'], 'unavailable')
        ci['artifacts'].append(archive)
        self.assertEqual(mapping.coverage(ci, lambda _: b'bad')['status'], 'unverified')
        review = {'go': mapping.coverage(ci, lambda _: data)}
        self.assertIn('100.0%', '\n'.join(mapping.summary(review)))
        self.assertIn('Go statement coverage', report.html_report({'ci': {'review': review}}))
        archive['expired'] = True
        self.assertEqual(mapping.coverage(ci, lambda _: self.fail())['status'], 'unavailable')

    def test_TRC_001_lineage(self):
        import json
        from acceptance_cases import cases, jest_rows
        tap = io.StringIO('ok 1 - group # time=3ms {\n    ok 1 - child # time=2ms\n}\n')
        self.assertEqual(list(cases('tunnel-worker', tap)), [('tunnel-worker', 'child', 'pass')])
        from acceptance_python import Results
        entries = [dict(line=1, name='value %i', id='J-1', dynamic=True)]
        stream = io.StringIO(json.dumps(dict(testResults=[dict(name='/private/abc.test.ts',
            assertionResults=[dict(fullName='secret ' + state, status=state, location=dict(line=1))
                              for state in ('passed', 'pending')])])))
        rows = list(jest_rows(stream))
        self.assertNotIn('secret', json.dumps(rows))
        path = 'mobileapp/src/abc.test.ts'
        data = mapping.inventory({path: dict(layer='L1', cases=entries)}, {}, {},
                                 {'jest': rows}, {path: ['it.each([1,2])("value %i", fn)']})
        entry = data['files'][0]['entries'][0]
        self.assertEqual(entry['instances'], [1, 2])
        self.assertEqual(entry['status'], 'skip')
        browser = 'tests/web/check.test.cjs'
        template = '`page at ${width}`'
        entries[0].update(name=template)
        files = {browser: dict(layer='L3', cases=entries)}
        lines = {browser: ['for (const width of [320, 820]) scenario(' + template + ', opts, fn)']}
        results = {'browser': [record('browser', 'page at 320', 'pass')]}
        self.assertEqual(mapping.inventory(files, {}, {}, results, lines)['gaps'], {'absent': 1})
        results['browser'].append(record('browser', 'page at 820', 'pass'))
        self.assertEqual(mapping.inventory(files, {}, {}, results, lines)['matches'], {'pass': 1})
        result = Results(io.StringIO(), False, 0)
        result.addSuccess(self)
        self.assertEqual(result.rows, [record('release_test_map_test.py', self._testMethodName, 'pass')])

    def test_TRC_002_scope(self):
        path = 'mobileapp/src/abc.test.ts'
        entries = [dict(line=2, name='example', id='x')]
        files = {path: dict(layer='L1', cases=entries)}
        lines = {path: ["describe('group', () => {", "  it('example', fn)"]}
        cases = {'jest': [record('abc.test.ts', 'group example', 'pass')]}
        self.assertEqual(mapping.inventory(files, {}, {}, cases, lines)['matches'], {'pass': 1})
        entries.append(dict(entries[0], id='y'))
        files['internal/a/a_test.go'] = dict(layer='L1', cases=[
            dict(line=1, name='BenchmarkA', id='z', kind='Benchmark')])
        data = mapping.inventory(files, {}, {}, cases, lines)
        self.assertEqual(data['matches'], dict(unknown=2, support=1))
        self.assertEqual(data['gaps'], dict(ambiguous=2))

    def test_TRC_003_gate(self):
        files, rows = {}, []
        for path, name in mapping.CORE | {('internal/new/a_test.go', 'TestNew')}:
            entries = files.setdefault(path, dict(layer='L1', cases=[]))['cases']
            entries.append(dict(line=1, name=name, id=name))
            rows.append(record(path.split('/')[-2], name, 'pass'))
        def mapped():
            return dict(mapping.inventory(files, {}, {}, {'go': rows}, baseline={}), baseline='v1.0.1')
        mapping.enforce(mapped())
        rows[-1]['result'] = 'skip'
        with self.assertRaises(ValueError):
            mapping.enforce(mapped())
        rows.pop()
        with self.assertRaises(ValueError):
            mapping.enforce(mapped())
        with self.assertRaises(ValueError):
            mapping.enforce(dict(mapped(), baseline=None))
        with self.assertRaises(ValueError):
            mapping.enforce(dict(mapped(), files=[], missingCore=['missing']))

    def test_TRC_004_plan(self):
        import ci
        import json
        import os
        import sys
        from contextlib import redirect_stdout
        from unittest.mock import patch

        for event in ('push', 'pull_request'):
            initial = dict(selected=['cross-build'], reasons=[], full=False)
            output = io.StringIO()
            with patch.dict(os.environ, {'GITHUB_OUTPUT': '', 'GITHUB_STEP_SUMMARY': ''}), \
                    patch.object(sys, 'argv', ['ci.py', 'plan', '--event', event, '--head', 'x']), \
                    patch.object(ci, 'changed_files', return_value=['mobileapp/src/version.ts']), \
                    patch.object(ci, 'classify', return_value=initial), \
                    patch.object(mapping, 'release_suites', return_value={'browser', 'jest'}), \
                    redirect_stdout(output):
                self.assertEqual(ci.main(), 0)
            jobs = {'cross-build'}
            if event == 'push':
                jobs.update(ci.JOBS)
            self.assertEqual(set(json.loads(output.getvalue())['selected']), jobs)
