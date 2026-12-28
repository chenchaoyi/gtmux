"""Tests for harness-agnostic AGENTS.md and cross-harness OpenSpec workflow guards."""
import csv
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

import acceptance_cases
import workflow_guard

ROOT = Path(__file__).resolve().parents[1]


def seed_valid_repo(root: Path) -> None:
    workflows = ", ".join(workflow_guard.REQUIRED_MOBILE_WORKFLOWS)
    (root / "AGENTS.md").write_text(
        f"# Repo guide\n\n- Mobile handoff: `{workflow_guard.REQUIRED_MOBILE_HANDOFF_HELPER}` ({workflows})\n",
        encoding="utf-8",
    )
    for pointer in workflow_guard.REQUIRED_POINTERS:
        (root / pointer).write_text("<!-- thin pointer -->\n@AGENTS.md\n", encoding="utf-8")
    for skill_root in workflow_guard.SKILL_ROOTS:
        for skill in workflow_guard.REQUIRED_OPENSPEC_SKILLS:
            skill_file = root / skill_root / skill / "SKILL.md"
            skill_file.parent.mkdir(parents=True, exist_ok=True)
            skill_file.write_text(f"---\nname: {skill}\n---\n", encoding="utf-8")
        for ref in workflow_guard.REQUIRED_OPENSPEC_REFERENCES:
            ref_file = root / skill_root / "openspec" / "references" / ref
            ref_file.parent.mkdir(parents=True, exist_ok=True)
            ref_file.write_text(f"# {ref}\n", encoding="utf-8")


class WorkflowGuardTests(unittest.TestCase):
    def test_real_repo_passes_workflow_guard(self):
        self.assertEqual(workflow_guard.check_repo(ROOT), [])

    def test_rejects_missing_symlinked_or_bloated_instructions(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed_valid_repo(root)
            (root / "AGENTS.md").unlink()
            self.assertTrue(any("AGENTS.md is missing" in e for e in workflow_guard.check_repo(root)))

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed_valid_repo(root)
            (root / "CLAUDE.md").unlink()
            (root / "CLAUDE.md").symlink_to("AGENTS.md")
            self.assertTrue(any("CLAUDE.md" in e and "symbolic link" in e for e in workflow_guard.check_repo(root)))

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed_valid_repo(root)
            (root / "CLAUDE.md").write_text("# Read AGENTS.md manually\n", encoding="utf-8")
            self.assertTrue(any("CLAUDE.md must import @AGENTS.md" in e for e in workflow_guard.check_repo(root)))

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed_valid_repo(root)
            (root / "GEMINI.md").write_text("@AGENTS.md\n## Duplicated section\n", encoding="utf-8")
            self.assertTrue(any("GEMINI.md" in e and "## " in e for e in workflow_guard.check_repo(root)))

    def test_rejects_missing_or_empty_cross_harness_openspec_skills(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed_valid_repo(root)
            (root / ".agents/skills/openspec-propose/SKILL.md").unlink()
            (root / ".claude/skills/openspec-archive-change/SKILL.md").write_text("   \n", encoding="utf-8")
            errs = workflow_guard.check_repo(root)
            self.assertTrue(any(".agents/skills/openspec-propose/SKILL.md" in e for e in errs), errs)
            self.assertTrue(any(".claude/skills/openspec-archive-change/SKILL.md" in e for e in errs), errs)

    def test_MDH_002_rejects_omitted_or_buried_mobile_delivery_handoff_rule(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed_valid_repo(root)
            (root / "AGENTS.md").write_text("# Repo guide without mobile helper\n", encoding="utf-8")
            errs = workflow_guard.check_repo(root)
            self.assertTrue(any(workflow_guard.REQUIRED_MOBILE_HANDOFF_HELPER in e for e in errs), errs)

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed_valid_repo(root)
            buried = "\n".join([f"line {i}" for i in range(workflow_guard.AGENTS_TOP_HEADER_LINES + 5)])
            (root / "AGENTS.md").write_text(
                f"{buried}\n{workflow_guard.REQUIRED_MOBILE_HANDOFF_HELPER}\n",
                encoding="utf-8",
            )
            errs = workflow_guard.check_repo(root)
            self.assertTrue(any("first 80 lines" in e for e in errs), errs)

    def test_DPM_001_rejects_missing_or_buried_dual_platform_workflows(self):
        for omitted in workflow_guard.REQUIRED_MOBILE_WORKFLOWS:
            with tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                seed_valid_repo(root)
                kept = [w for w in workflow_guard.REQUIRED_MOBILE_WORKFLOWS if w != omitted]
                (root / "AGENTS.md").write_text(
                    f"# Repo guide\n\n- Mobile handoff: {workflow_guard.REQUIRED_MOBILE_HANDOFF_HELPER} {' '.join(kept)}\n",
                    encoding="utf-8",
                )
                errs = workflow_guard.check_repo(root)
                self.assertTrue(any(omitted in e and "first 80 lines" in e for e in errs), errs)

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed_valid_repo(root)
            buried = "\n".join([f"line {i}" for i in range(workflow_guard.AGENTS_TOP_HEADER_LINES + 5)])
            (root / "AGENTS.md").write_text(
                f"# Repo guide\n- {workflow_guard.REQUIRED_MOBILE_HANDOFF_HELPER}\n{buried}\n"
                f"{' '.join(workflow_guard.REQUIRED_MOBILE_WORKFLOWS)}\n",
                encoding="utf-8",
            )
            errs = workflow_guard.check_repo(root)
            for wf in workflow_guard.REQUIRED_MOBILE_WORKFLOWS:
                self.assertTrue(any(wf in e and "first 80 lines" in e for e in errs), errs)


class HistoricalGuardTests(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.repo = Path(scratch.name)
        self.git("init", "-q")
        self.git("config", "user.name", "Test")
        self.git("config", "user.email", "test@example.invalid")
        self.old = "async def store(client, value):\n    check(value)\n    client.send(value)\n    finish(value)\n"
        self.fixed = self.old.replace("client.send", "await client.send")
        self.first = self.commit(self.old, "Initial")
        self.repair = self.commit(self.fixed, "fix(queue): await delivery")

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.repo, text=True).strip()

    def commit(self, source, message, path="queue.py"):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(source)
        self.git("add", path)
        self.git("-c", "commit.gpgsign=false", "commit", "-qm", message)
        return self.git("rev-parse", "HEAD")

    def guard(self, base, *args, cwd=None):
        return subprocess.run([sys.executable, ROOT / "scripts/regression_guard.py", "--base", base, *args],
                              cwd=cwd or self.repo, text=True, capture_output=True)

    def test_HRG_001_restored_code_and_forward_controls(self):
        self.assertEqual(self.guard(self.first).returncode, 0)
        unrelated = self.commit(self.fixed + "\nversion = 2\n", "Add version")
        self.assertEqual(self.guard(self.repair).returncode, 0)
        self.commit("version = 3\n" + self.old.replace("send(value)", "send( value )"), "Change queue")
        result = self.guard(unrelated)
        self.assertEqual(result.returncode, 1)
        self.assertIn(self.repair, result.stdout)
        self.assertIn("queue.py", result.stdout)
        # Two independent changes in one repair. Undoing only the second
        # must not require that the first change is also lost.
        second = self.old.replace("store", "upload").replace("send", "write")
        self.commit(self.old + second, "Another path")
        fixed = self.commit(self.fixed + second.replace("client.write", "await client.write"),
                            "Queue changes\n\nFix two missing awaits.")
        self.commit(self.fixed + second, "Simplify")
        result = self.guard(fixed)
        self.assertEqual(result.returncode, 1)
        self.assertIn(fixed, result.stdout)

    def test_HRG_002_incomplete_history_and_ambiguous_windows(self):
        self.assertNotEqual(self.guard("unknown").returncode, 0)
        shallow = self.repo / "shallow"
        self.git("clone", "-q", "--depth=1", self.repo.as_uri(), str(shallow))
        self.assertNotEqual(self.guard("HEAD", cwd=shallow).returncode, 0)
        self.commit(self.old, "fix: synthetic example", "fixtures/queue.py")
        self.commit(self.old * 2, "Duplicate examples")
        self.assertEqual(self.guard(self.repair).returncode, 0)
        report = self.repo / "report.csv"
        result = self.guard("HEAD", "--audit", str(report))
        self.assertEqual(result.returncode, 0, result.stderr)
        with report.open() as stream:
            rows = list(csv.DictReader(stream))
        self.assertEqual(len(rows), 4)
        self.assertEqual(rows[1]["paired_files"], "1")
        self.assertEqual(rows[2]["paired_files"], "0")
        self.assertTrue(all(not row["prior_alerts"] for row in rows))

    def test_HRG_003_workflow_and_unbounded_probes(self):
        ci = (ROOT / ".github/workflows/ci.yml").read_text()
        quality = ci.split("\n  quality:\n", 1)[1].split("\n  test:\n", 1)[0]
        self.assertIn("fetch-depth: 0", quality)
        self.assertIn('python3 scripts/regression_guard.py --base "$REPAIR_BASE"', quality)
        self.assertIn("npm run typecheck", ci)
        self.assertIn("npm run lint", ci)
        scripts = json.loads((ROOT / "mobileapp/package.json").read_text())["scripts"]
        self.assertIn("e2e/tsconfig.json", scripts["typecheck"])
        self.assertIn("e2e", scripts["lint"])
        self.assertIn("make probe-check", quality)
        self.assertIn("npm run typecheck", scripts["check"])
        self.assertIn("npm run lint", scripts["check"])
        race = ci.split("      - name: go test (race + coverage)", 1)[1].split("      - name:", 1)[0]
        self.assertIn('acceptance_cases.py regressions "$RUNNER_TEMP/go.raw"', race)
        self.assertNotIn('exit 0', race)
        rows = [dict(Package="github.com/chenchaoyi/gtmux/internal/" + pkg, Test=name, Action="pass")
                for pkg, name in acceptance_cases.REGRESSIONS]
        self.assertTrue({1542, 1160, 1156, 1109} <= set(acceptance_cases.REGRESSIONS.values()))

        def check(events):
            acceptance_cases.require_regressions(io.StringIO("\n".join(map(json.dumps, events))))

        check(rows)
        for invalid in ([], [rows[0], rows[0]], [dict(rows[0], Action="skip")],
                        [dict(rows[0], Package="example.org/internal/terminal")],
                        [dict(rows[0], Test=rows[0]["Test"] + "/child")]):
            with self.assertRaisesRegex(SystemExit, rows[0]["Test"]):
                check(invalid + rows[1:])
        probe = self.repo / "sample.go"
        cmd = ["go", "run", "./scripts/probeguard", str(self.repo)]
        probe.write_text('package sample\nimport runner "os/exec"\n'
                         'func run(){ job := runner.Command("tool"); job.CombinedOutput() }\n')
        result = subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("synchronous probe", result.stderr)
        probe.write_text(probe.read_text().replace('Command("tool")', 'CommandContext(ctx,"tool")'))
        subprocess.run(cmd, cwd=ROOT, check=True)


if __name__ == "__main__":
    unittest.main()
