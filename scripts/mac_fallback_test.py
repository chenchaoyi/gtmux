import unittest
from unittest.mock import patch

import mac_fallback as m


class RecoveryTests(unittest.TestCase):
    def test_VMF_001_capacity(self):
        job = dict(status='completed', conclusion='cancelled', runner_id=0, steps=[],
                   labels=['xcode-27'], created_at='2026-01-01T00:00:00Z',
                   completed_at='2026-01-01T00:15:00Z')
        notes = [dict(annotation_level='failure', message=m.CAPACITY)]
        self.assertTrue(m.capacity(job, notes))
        for change in [dict(runner_id=1), dict(steps=[{}]), dict(status='queued'),
                       dict(conclusion='failure'), dict(labels=['macos-26']), dict(labels=['self-hosted'])]:
            self.assertFalse(m.capacity(dict(job, **change), notes))
        self.assertFalse(m.capacity(job, []))
        self.assertFalse(m.capacity(job, notes * 2))
        self.assertTrue(m.queued(dict(job, status='queued'), 900))
        self.assertFalse(m.queued(dict(job, status='queued'), 901))
        tag = 'v1.2.3'
        run = dict(id=4, head_branch=tag, status='completed', conclusion='failure')
        with patch.object(m, 'current', return_value='abc'), patch.object(m, 'output', side_effect=['tag','abc']*2), \
                patch.object(m, 'gh', return_value={'workflow_runs':[run]}), \
                patch.object(m.reports, 'pages', return_value=[]), patch.object(m, 'guard') as guard, \
                patch.object(m.subprocess, 'run') as build:
            guard.side_effect = ValueError('No capacity evidence')
            with self.assertRaises(ValueError):
                m.watch(tag, 300, False)
            build.assert_not_called()
            guard.side_effect = None
            m.watch(tag, 300, False)
            build.assert_called_once_with(['macapp/release.sh', tag], check=True)

    def test_MQP_001_preflight(self):
        job = dict(status='queued', steps=[], created_at='2026-01-01T00:00:00Z',
                   completed_at='2026-01-01T00:05:00Z')
        self.assertFalse(m.queued(job, 300))
        for runner in (None, 0):
            pending = dict(job, runner_id=runner)
            self.assertTrue(m.queued(pending, 300))
            self.assertFalse(m.queued(pending, 301))
            self.assertFalse(m.queued(dict(pending, steps=[{}]), 300))
            self.assertFalse(m.queued(dict(pending, status='in_progress'), 300))
        self.assertFalse(m.queued(dict(job, runner_id=123), 300))
        cancelled = dict(job, runner_id=None, status='completed', conclusion='cancelled', labels=['xcode-27'])
        self.assertFalse(m.capacity(cancelled, [dict(annotation_level='failure', message=m.CAPACITY)]))

    def test_VMF_002_host(self):
        ready = 10 * 1024**3
        self.assertEqual(m.prerequisites('Darwin', ready, ready, {'go': True}, {'key': 'secret'}), [])
        self.assertEqual(m.prerequisites('Linux', 0, 0, {'go': None}, {'key': 'secret', 'token': ''}),
                         ['macOS', '4 GiB free disk', '8 GiB RAM', 'go', 'token'])

    def test_LSF_002_disk_and_ram(self):
        def issues(disk, ram):
            return m.prerequisites('Darwin', disk, ram, {'go': True}, {'key': 'set'})

        gib = 1024**3
        self.assertEqual(issues(4 * gib, 8 * gib), [])
        self.assertEqual(issues(4 * gib - 1, 8 * gib), ['4 GiB free disk'])
        self.assertEqual(issues(4 * gib, 8 * gib - 1), ['8 GiB RAM'])

    def test_VMF_003_binding(self):
        ci = dict(run=2, attempt=1, cases={}, jobs=[])
        record = dict(local=True, source='abc', tag='v1.2.3', mac_sha256='def', cli_run=3, ci=ci)
        args = ('v1.2.3', 'abc', 'def', 3, ci)
        self.assertTrue(m.bound(record, *args))
        for change in [dict(local=False), dict(source='other'), dict(mac_sha256='other'),
                       dict(cli_run=4), dict(ci=dict(ci, attempt=2))]:
            self.assertFalse(m.bound(dict(record, **change), *args))
        identity = 'TeamIdentifier=0123456789\nIdentifier=com.gtmux.menubar\nAuthority=Developer ID Application: test'
        m.verify_identity(identity, '0123456789')
        with self.assertRaises(ValueError):
            m.verify_identity(identity, '1234567890')

    def test_VMF_004_race(self):
        self.assertFalse(m.idle([dict(status='queued')]))
        expected = dict(assets=[dict(id=1, name='mac', digest='abc')])
        with patch.object(m, 'unallocated', return_value=(5, {})), patch.object(m, 'gh', return_value=expected):
            m.verify_snapshot('tag', 'source', 'head', 5, expected)
            with self.assertRaises(ValueError):
                m.verify_snapshot('tag', 'source', 'head', 4, expected)
            with self.assertRaises(ValueError):
                m.verify_snapshot('tag', 'source', 'head', 5, dict(assets=[dict(id=2, name='mac', digest='abc')]))
        with patch.object(m, 'gh', return_value={'object': {'sha':'new'}}), self.assertRaises(ValueError):
            m.unallocated('tag', 'old', 'source')

    def test_VMF_005_delivery(self):
        ci = dict(run=2, attempt=1, jobs=[], cases={}, earlier_jobs=[], artifacts=[])
        job = dict(created_at='2026-01-01T00:00:00Z', completed_at='2026-01-01T00:15:00Z')
        with patch.object(m.reports, 'pages', return_value=[]), patch.object(m.reports, 'publish') as publish:
            m.delivery_report('v1.2.3', 'abc', 'head', 3, job, ci, 'def', {'mac':'matched'}, 'failure')
            report, prefix, _ = publish.call_args.args
        self.assertIn('local-3-failure', prefix)
        for value in ('900 s', 'No runner assigned', 'Matched', 'Not checked', 'failure', 'Verified'):
            self.assertIn(value, m.reports.markdown(report))
            self.assertIn(value, m.reports.html_report(report))
