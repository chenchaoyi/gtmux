import unittest
from delivery_source import DeliveryError, resolve_android_ci_source, validate_android_jobs


PARALLEL = [
    "Android QA build and native policies",
    "Android phone emulator flows",
    "Android tablet emulator flows",
]


class AndroidJobsTests(unittest.TestCase):
    def rows(self, names, sha="a" * 40):
        return [{"name": name, "head_sha": sha, "status": "completed", "conclusion": "success"} for name in names]

    def run_row(self, sha, run_id=1, status="completed", conclusion="success"):
        return {
            "id": run_id,
            "head_sha": sha,
            "head_branch": "main",
            "event": "push",
            "run_number": run_id,
            "run_attempt": 1,
            "status": status,
            "conclusion": conclusion,
        }

    def test_legacy_and_parallel_sources(self):
        validate_android_jobs("a" * 40, self.rows(["Android build and emulator flows"]))
        validate_android_jobs("a" * 40, self.rows(PARALLEL))

    def test_no_missing_failed_duplicate_or_mixed_gate_can_pass(self):
        rows = self.rows(PARALLEL)
        for bad in [[], rows[:2], rows + rows[:1], rows + self.rows(["Android build and emulator flows"])]:
            with self.subTest(bad=bad), self.assertRaises(DeliveryError): validate_android_jobs("a" * 40, bad)
        for field, value in [("head_sha", "b" * 40), ("status", "queued"), ("conclusion", "failure"), ("conclusion", "skipped")]:
            bad = [dict(row) for row in rows]; bad[-1][field] = value
            with self.subTest(field=field, value=value), self.assertRaises(DeliveryError): validate_android_jobs("a" * 40, bad)

    def test_scv005_resolve_android_ci_source_exact_and_verified_ancestor(self):
        sha_base = "1" * 40
        sha_docs = "2" * 40
        sha_stamp = "3" * 40
        parents = {sha_stamp: sha_docs, sha_docs: sha_base, sha_base: None}
        runs_by_sha = {
            sha_stamp: [self.run_row(sha_stamp, 30)],
            sha_docs: [self.run_row(sha_docs, 20)],
            sha_base: [self.run_row(sha_base, 10)],
        }
        jobs_by_run = {
            30: self.rows(["Mobile checks"], sha=sha_stamp),
            20: self.rows(["Core tests"], sha=sha_docs),
            10: self.rows(PARALLEL, sha=sha_base),
        }

        # Exact commit with passing Android jobs returns immediately without walking.
        got_exact = resolve_android_ci_source(
            sha_base,
            fetch_runs=lambda s: runs_by_sha[s],
            fetch_jobs=lambda r: jobs_by_run[r["id"]],
            git_parent=lambda _: self.fail("should not walk when exact source passed Android jobs"),
            needs_android_fn=lambda _p, _c: self.fail("should not classify when exact source passed"),
        )
        self.assertEqual(got_exact, sha_base)

        # Release-metadata stamp over docs-only commit over Android-tested base resolves cleanly.
        got_ancestor = resolve_android_ci_source(
            sha_stamp,
            fetch_runs=lambda s: runs_by_sha[s],
            fetch_jobs=lambda r: jobs_by_run[r["id"]],
            git_parent=lambda s: parents[s],
            needs_android_fn=lambda _p, _c: False,
        )
        self.assertEqual(got_ancestor, sha_base)

    def test_scv005_resolve_android_ci_source_fails_closed_on_android_change_or_failed_ci(self):
        sha_base = "1" * 40
        sha_touch = "2" * 40
        runs_by_sha = {
            sha_touch: [self.run_row(sha_touch, 20)],
            sha_base: [self.run_row(sha_base, 10)],
        }
        jobs_by_run = {
            20: self.rows(["Mobile checks"], sha=sha_touch),
            10: self.rows(PARALLEL, sha=sha_base),
        }

        # Commit touching Android-affecting files without Android jobs MUST fail closed.
        with self.assertRaises(DeliveryError):
            resolve_android_ci_source(
                sha_touch,
                fetch_runs=lambda s: runs_by_sha[s],
                fetch_jobs=lambda r: jobs_by_run[r["id"]],
                git_parent=lambda s: sha_base if s == sha_touch else None,
                needs_android_fn=lambda _p, _c: True,
            )

        # Failed main CI on the source commit itself MUST fail closed even if ancestor passed.
        failed_runs = dict(runs_by_sha)
        failed_runs[sha_touch] = [self.run_row(sha_touch, 20, conclusion="failure")]
        with self.assertRaises(DeliveryError):
            resolve_android_ci_source(
                sha_touch,
                fetch_runs=lambda s: failed_runs[s],
                fetch_jobs=lambda r: jobs_by_run[r["id"]],
                git_parent=lambda s: sha_base if s == sha_touch else None,
                needs_android_fn=lambda _p, _c: False,
            )
