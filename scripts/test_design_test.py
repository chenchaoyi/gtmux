import copy
import importlib.util
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import Mock

import test_design as td


class TestDesignTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.path = 'sample.test.ts'
        (self.root / self.path).write_text("test('case A', () => expect(1).toBe(1));\n")
        self.plan_name = 'docs/test/designs/sample.json'
        self.plan = {'id': 'sample', 'status': 'reviewed', 'review': {'reviewer': 'fixture self-review', 'date': '2026-11-05', 'decision': 'proceed', 'notes': 'failure and scope reviewed'}, 'cases': [{'id': 'S-1', 'layer': 'L1', 'description': 'observable result', 'setup': 'synthetic', 'action': 'exercise', 'expected': 'equal', 'planned_files': [self.path]}]}
        self.plan['seal'] = td.seal(self.plan)
        self.catalogue = {'files': {self.path: {'sha256': td.sha((self.root / self.path).read_bytes()), 'layer': 'L1', 'stack': 'fixture', 'cases': []}}}
        self.mappings = {self.path: {'cases': ['S-1'], 'selectors': ['case A']}}

    def check(self):
        return td.validate(self.root, self.catalogue, self.mappings, {self.plan_name: self.plan}, {self.path})

    def test_MRP_002_review_decisions(self):
        body = 'Regression: fix S-1\nSuite review: move assertions to the reducer\nManual check: swipe -> editor stays open'
        changed = [self.path]
        check = td.review_errors
        self.assertFalse(check(body, changed, self.mappings, {}))
        self.assertFalse(check('Regression: change\nSuite review: keep independent checks\nManual check: none', [], {}, {}))
        self.assertTrue(check(body, [], self.mappings, {}))
        self.assertTrue(check(body, changed, self.mappings, {'old.test.ts': self.mappings[self.path]}))
        for bad in [None, body.replace('S-1', 'S-1 unknown'), body.replace('fix S-1', 'fix'),
                    body.replace('move assertions to the reducer', 'keep'), body.replace(' -> ', ' '),
                    body + '\nRegression: change', body.replace('fix S-1', '$(private)')]:
            errors = check(bad, changed, self.mappings, {})
            self.assertTrue(errors)
            self.assertNotIn('private', str(errors))

    def test_TD_001_valid_review_and_changed_source_guard(self):
        self.assertEqual(self.check(), [])
        (self.root / self.path).write_text('changed')
        self.assertTrue(any('source changed' in e for e in self.check()))
        with self.assertRaises(ValueError):
            td.refresh_catalogue(self.root, self.catalogue, {}, {self.plan_name:self.plan}, {self.path})
        (self.root / self.path).write_text('case A changed')
        refreshed = td.refresh_catalogue(self.root, self.catalogue, self.mappings, {self.plan_name:self.plan}, {self.path})
        self.assertEqual(td.validate(self.root, refreshed, self.mappings, {self.plan_name:self.plan}, {self.path}), [])
        (self.root / self.path).write_text('changed')
        self.assertTrue(any('selector' in e for e in self.check()))

    def test_TD_002_seal_required_fields_layers_paths(self):
        original = copy.deepcopy(self.plan)
        for key, value in [('expected', ''), ('layer', 'RN'), ('planned_files', ['../escape'])]:
            self.plan = copy.deepcopy(original)
            self.plan['cases'][0][key] = value
            self.assertTrue(self.check())
        self.plan = copy.deepcopy(original)
        self.plan['review']['notes'] = 'changed after review'
        self.assertTrue(any('changed design' in e for e in self.check()))
        self.plan = original
        self.mappings['../escape'] = self.mappings[self.path]
        self.assertTrue(any('Unsafe' in e for e in self.check()))

    def test_TD_003_unlisted_test_missing_source_and_missing_case(self):
        self.catalogue['files'].clear()
        self.assertTrue(any('catalogue' in e for e in self.check()))
        self.catalogue['files'][self.path] = {'sha256': '0'*64}
        (self.root / self.path).unlink()
        self.assertTrue(any('Missing/unsafe' in e for e in self.check()))
        self.mappings[self.path]['cases'] = ['unknown']
        self.assertTrue(any('outside reviewed' in e for e in self.check()))

    def git(self, *args):
        return subprocess.check_output(['git', *args], cwd=self.root, stderr=subprocess.DEVNULL).decode().strip()

    def commit(self):
        self.git('add', '.')
        self.git('-c', 'user.name=Synthetic Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'fixture')
        return self.git('rev-parse', 'HEAD')

    def test_TD_004_history_rejects_same_commit_review_and_accepts_prior_review(self):
        self.git('init', '-q')
        (self.root / self.path).unlink()
        (self.root / 'README').write_text('fixture')
        base = self.commit()
        design = self.root / self.plan_name
        design.parent.mkdir(parents=True)
        design.write_text(json.dumps(self.plan))
        (self.root / self.path).write_text('case A')
        together = self.commit()
        errors = td.history_errors(self.root, base, together, self.mappings, {self.plan_name: self.plan})
        self.assertTrue(any('earlier commit' in e for e in errors))
        # A second independent fixture starts with the reviewed design already present.
        (self.root / self.path).unlink()
        reviewed = self.commit()
        (self.root / self.path).write_text('case A')
        head = self.commit()
        self.assertEqual(td.history_errors(self.root, reviewed, head, self.mappings, {self.plan_name: self.plan}), [])
        (self.root / self.path).write_text('case A changed again')
        reused = self.commit()
        self.assertTrue(td.history_errors(self.root, head, reused, self.mappings, {self.plan_name:self.plan}))
        self.assertTrue(td.history_errors(self.root, 'bad', head, self.mappings, {self.plan_name: self.plan}))
        self.assertTrue(td.history_errors(self.root, reviewed, head, {}, {self.plan_name: self.plan}))
        self.plan['cases'][0]['planned_files'].append('new-helper.cjs')
        self.plan['seal'] = td.seal(self.plan)
        design.write_text(json.dumps(self.plan))
        (self.root / 'new-helper.cjs').write_text('case A helper')
        helper_head = self.commit()
        helper_errors = td.history_errors(self.root, head, helper_head, {'new-helper.cjs':{'cases':['S-1'],'selectors':['case A']}}, {self.plan_name:self.plan})
        self.assertTrue(any('new-helper.cjs' in error and 'earlier commit' in error for error in helper_errors))


    def test_TD_005_removal_requires_rationale_and_absence(self):
        self.mappings[self.path] = {'cases': ['S-1'], 'removed': True}
        self.assertTrue(any('Removal' in e for e in self.check()))
        (self.root / self.path).unlink()
        self.catalogue['files'].clear()
        self.mappings[self.path]['reason'] = 'Moved to explicit manual tools; capability retained'
        self.assertEqual(td.validate(self.root, self.catalogue, self.mappings, {self.plan_name: self.plan}, set()), [])
        # A rename must account for the deleted name, even when Git would detect
        # an exact rename and otherwise report only the destination.
        (self.root / self.path).write_text('case A')
        self.git('init', '-q')
        (self.root / 'README').write_text('fixture')
        base = self.commit()
        self.plan['cases'][0]['planned_files'].append('renamed.test.ts')
        self.plan['seal'] = td.seal(self.plan)
        design = self.root / self.plan_name
        design.parent.mkdir(parents=True)
        design.write_text(json.dumps(self.plan))
        self.commit()
        (self.root / self.path).rename(self.root / 'renamed.test.ts')
        head = self.commit()
        errors = td.history_errors(self.root, base, head, {'renamed.test.ts': {'cases':['S-1'], 'selectors':['case A']}}, {self.plan_name:self.plan})
        self.assertIn('Changed test lacks reviewed mapping: ' + self.path, errors)


    def test_ND_003_native_runner_uses_production_sources_and_propagates_failures(self):
        path = td.ROOT / 'mobileapp/scripts/check-native-documents.py'
        spec = importlib.util.spec_from_file_location('native_oracles', path)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        execute = Mock()
        module.run(Path('/synthetic/mobileapp'), execute)
        self.assertEqual(execute.call_count, 4)
        for call in (execute.call_args_list[0], execute.call_args_list[2]):
            argv = call.args[0]
            self.assertIn('-Onone', argv)
            self.assertIn('-module-cache-path', argv)
            self.assertTrue(any('/ios/Documents/' in a for a in argv))
            self.assertEqual(call.kwargs, {'check': True})
        for fail_at in (0, 1, 2, 3):
            calls = [None]*4
            calls[fail_at] = subprocess.CalledProcessError(1, ['synthetic'])
            with self.assertRaises(subprocess.CalledProcessError):
                module.run(Path('/synthetic/mobileapp'), Mock(side_effect=calls))
        workflow = (td.ROOT / '.github/workflows/ci.yml').read_text()
        self.assertIn('python3 mobileapp/scripts/check-native-documents.py', workflow)

    def test_WFH_001_incremental_case_addition_preserves_untouched_historical_cases(self):
        self.git('init', '-q')
        design_1 = self.root / self.plan_name
        design_1.parent.mkdir(parents=True, exist_ok=True)
        design_1.write_text(json.dumps(self.plan))
        mapping_path = self.root / td.MAPPING
        mapping_path.parent.mkdir(parents=True, exist_ok=True)
        mapping_path.write_text(json.dumps(self.mappings))
        cat_path = self.root / td.CATALOGUE
        cat_path.write_text(json.dumps(self.catalogue))
        base = self.commit()

        # Commit 1: seal a new plan S-2 without touching historical sample.json (S-1).
        plan_2_name = 'docs/test/designs/incremental.json'
        plan_2 = {
            'id': 'incremental',
            'status': 'reviewed',
            'review': {'reviewer': 'fixture self-review', 'date': '2026-11-28', 'decision': 'proceed', 'notes': 'incremental case'},
            'cases': [{'id': 'S-2', 'layer': 'L1', 'description': 'new case', 'setup': 'synthetic', 'action': 'run', 'expected': 'pass', 'planned_files': [self.path]}],
        }
        plan_2['seal'] = td.seal(plan_2)
        (self.root / plan_2_name).write_text(json.dumps(plan_2))
        self.commit()

        # Commit 2: append case B to existing sample.test.ts while keeping ['S-1', 'S-2'].
        (self.root / self.path).write_text("test('case A', () => expect(1).toBe(1));\ntest('case B', () => expect(2).toBe(2));\n")
        merged_mappings = {self.path: {'cases': ['S-1', 'S-2'], 'selectors': ['case A', 'case B']}}
        mapping_path.write_text(json.dumps(merged_mappings))
        head = self.commit()
        plans = {self.plan_name: self.plan, plan_2_name: plan_2}
        self.assertEqual(td.history_errors(self.root, base, head, merged_mappings, plans), [])

        # Modifying the existing test file again without adding a case or re-sealing any mapped plan still fails closed.
        (self.root / self.path).write_text("test('case A', () => expect(1).toBe(1));\ntest('case B', () => expect(3).toBe(3));\n")
        unreviewed_head = self.commit()
        self.assertTrue(td.history_errors(self.root, head, unreviewed_head, merged_mappings, plans))

    def test_ENG_002_refresh_prunes_removed_selectors_and_infers_stack(self):
        go_path = 'internal/radar/sample_test.go'
        (self.root / go_path).parent.mkdir(parents=True, exist_ok=True)
        (self.root / go_path).write_text("package radar\nfunc TestA() {}\nfunc TestB() {}\n")
        plan = copy.deepcopy(self.plan)
        plan['cases'][0]['planned_files'] = [self.path, go_path]
        plan['seal'] = td.seal(plan)
        mappings = {
            self.path: {'cases': ['S-1'], 'selectors': ['case A']},
            go_path: {'cases': ['S-1'], 'selectors': ['TestA', 'TestB']},
        }
        refreshed = td.refresh_catalogue(self.root, self.catalogue, mappings, {self.plan_name: plan}, {self.path, go_path})
        self.assertEqual(refreshed['files'][go_path]['stack'], 'go:internal')
        self.assertEqual([c['name'] for c in refreshed['files'][go_path]['cases']], ['TestA', 'TestB'])
        # Removing TestB from mappings without touching go_path bytes must prune the orphaned reviewed-selector.
        mappings[go_path] = {'cases': ['S-1'], 'selectors': ['TestA']}
        pruned = td.refresh_catalogue(self.root, refreshed, mappings, {self.plan_name: plan}, {self.path, go_path})
        self.assertEqual([c['name'] for c in pruned['files'][go_path]['cases']], ['TestA'])

    def test_WODH_001_retired_cases_and_planned_files_validate_with_rationale(self):
        plan = copy.deepcopy(self.plan)
        plan['cases'][0]['planned_files'] = ['legacy/sample.test.ts', self.path]
        plan['cases'].append({
            'id': 'S-RETIRED',
            'layer': 'L1',
            'description': 'retired historical expectation',
            'setup': 'synthetic',
            'action': 'exercise',
            'expected': 'superseded by S-1',
            'planned_files': [self.path],
        })
        plan['seal'] = td.seal(plan)
        original_seal = plan['seal']
        retired = {
            'cases': {
                'S-RETIRED': {
                    'status': 'retired',
                    'design': self.plan_name,
                    'replaced_by': ['S-1'],
                    'reason': 'Superseded by S-1 after review; preserve sealed design untouched.',
                },
            },
            'planned_files': {
                'S-1': {
                    'legacy/sample.test.ts': {
                        'status': 'retired',
                        'design': self.plan_name,
                        'replaced_by': self.path,
                        'reason': 'Implemented at sample.test.ts instead of legacy/sample.test.ts.',
                    },
                },
            },
        }
        self.assertEqual(td.validate(self.root, self.catalogue, self.mappings, {self.plan_name: plan}, {self.path}, retired=retired), [])
        self.assertEqual(plan['seal'], original_seal)

        # Malformed retired records must fail closed.
        bad_cases = [
            lambda r: r['cases']['S-RETIRED'].update({'reason': '   '}),
            lambda r: r['cases']['S-RETIRED'].update({'status': 'active'}),
            lambda r: r['cases']['S-RETIRED'].update({'design': 'docs/test/designs/other.json'}),
            lambda r: r['cases']['S-RETIRED'].update({'replaced_by': ['UNKNOWN']}),
            lambda r: r['cases']['S-RETIRED'].update({'replaced_by': ['S-RETIRED']}),
            lambda r: r['cases'].update({'NO-SUCH-CASE': {'status': 'retired', 'design': self.plan_name, 'reason': 'x'}}),
            lambda r: r['planned_files']['S-1']['legacy/sample.test.ts'].update({'reason': ''}),
            lambda r: r['planned_files']['S-1']['legacy/sample.test.ts'].update({'replaced_by': 'missing.test.ts'}),
            lambda r: r['planned_files']['S-1'].update({'unplanned.test.ts': {'status': 'retired', 'design': self.plan_name, 'reason': 'x'}}),
        ]
        for mutate in bad_cases:
            broken = copy.deepcopy(retired)
            mutate(broken)
            self.assertTrue(td.validate(self.root, self.catalogue, self.mappings, {self.plan_name: plan}, {self.path}, retired=broken))

        # A retired case cannot remain actively mapped.
        active_retired_mappings = copy.deepcopy(self.mappings)
        active_retired_mappings[self.path]['cases'] = ['S-1', 'S-RETIRED']
        errs = td.validate(self.root, self.catalogue, active_retired_mappings, {self.plan_name: plan}, {self.path}, retired=retired)
        self.assertTrue(any('still actively mapped' in e for e in errs))

        # A retired planned file cannot still exist on disk.
        (self.root / 'legacy').mkdir()
        (self.root / 'legacy/sample.test.ts').write_text('// revived\n')
        errs = td.validate(self.root, self.catalogue, self.mappings, {self.plan_name: plan}, {self.path}, retired=retired)
        self.assertTrue(any('still exists' in e for e in errs))

        # Verify the repository's explicit historical retirements and CI policy-only classification.
        repo_retired = td.load_retired(td.ROOT)
        self.assertIn('KBA-003', repo_retired['cases'])
        self.assertEqual(repo_retired['cases']['KBA-003']['status'], 'retired')
        self.assertIn('internal/server/client_contract_test.go', repo_retired['planned_files']['CT-HTTP'])
        self.assertEqual(repo_retired['planned_files']['CT-HTTP']['internal/server/client_contract_test.go']['status'], 'retired')
        for design_rel in ('docs/test/designs/kb-review-alt-20261114.json', 'docs/test/designs/contracts-behavior-20261105.json'):
            design_doc = json.loads((td.ROOT / design_rel).read_text())
            self.assertEqual(design_doc['seal'], td.seal(design_doc))
        import ci
        self.assertEqual(ci.classify([td.RETIRED])['selected'], [])
        self.assertFalse(ci.classify([td.RETIRED])['full'])

    def test_WODH_002_unretired_unreferenced_cases_and_missing_planned_files_fail(self):
        # Unreferenced reviewed case without retirement must fail closed.
        plan_unref = copy.deepcopy(self.plan)
        plan_unref['cases'].append({
            'id': 'S-ORPHAN',
            'layer': 'L1',
            'description': 'unmapped case',
            'setup': 'synthetic',
            'action': 'exercise',
            'expected': 'must be mapped or retired',
            'planned_files': [self.path],
        })
        plan_unref['seal'] = td.seal(plan_unref)
        errs = td.validate(self.root, self.catalogue, self.mappings, {self.plan_name: plan_unref}, {self.path})
        self.assertTrue(any('Unreferenced design case' in e and 'S-ORPHAN' in e for e in errs))

        # Active case listing a missing planned file without removal or retirement must fail closed.
        plan_missing = copy.deepcopy(self.plan)
        plan_missing['cases'][0]['planned_files'] = ['missing/moved_test.go', self.path]
        plan_missing['seal'] = td.seal(plan_missing)
        errs = td.validate(self.root, self.catalogue, self.mappings, {self.plan_name: plan_missing}, {self.path})
        self.assertTrue(any('Missing planned file' in e and 'missing/moved_test.go' in e for e in errs))


if __name__ == '__main__':
    unittest.main()
