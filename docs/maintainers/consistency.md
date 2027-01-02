# RULE — spec ⇄ code ⇄ test consistency (REQUIRED; part of "done")

A 2026-07-12 audit found docs/specs/tests drifting from the code (e.g. the
`self-hosted-tunnel` change was fully implemented — `internal/app/tunnelself.go` —
yet its `tasks.md` sat at 0/14 and it was never archived). To stop that drift, a PR
that changes the **observable behavior of a spec'd capability is NOT done** until,
in the **same PR**:

1. **Spec updated** — edit the relevant `openspec/specs/<capability>/spec.md` (small
   change) or land it via an `openspec/changes/<id>` proposal (non-trivial). A
   behavior change with no spec delta is incomplete.
2. **Tests updated** — add/adjust the test(s) that pin the new behavior (Go
   `*_test.go` / mobile jest / e2e). "It builds" is not coverage.
3. **Docs/memory corrected** — any doc, memory, or `AGENTS.md` line that cites the
   changed file / flag / behavior is fixed in the same PR. No stale references.
4. **CLI surface documented (usage/docs drift)** — a NEW or RENAMED command must be
   reflected everywhere a user or reader looks, in the same PR: the `AGENTS.md` command
   list (**enforced** — `check-design.sh` fails a dispatched command that isn't listed;
   add genuinely-internal ones to its `HIDDEN` allowlist), the **command table**
   (`internal/app/helpdata.go` — one entry with its group, both language halves, whether
   it writes, and each flag's values/ceiling/companions; `help.go` renders it as the
   screen, as that command's own `--help`, and as `gtmux --help --json`, and a Go test
   fails a dispatched command missing from it), a `## gtmux <cmd>` section in
   `docs/cli.md`, and — if it adds/changes an HTTP surface — `api/contract.md`. (This
   rule exists because `attach` once shipped absent from the usage + `docs/cli.md`.)
5. **Docs conformance (enforced, with a stated boundary)** — `check-design.sh` now also
   checks the docs claims that HAVE a machine-readable source: every wake class must be
   taught in BOTH `docs/cli.md`'s class table and the seeded playbook (a class taught in
   neither is a knock HQ's charter never mentions — `usage·warn` and `stuck·waiting` did
   exactly that for months); retired tokens must not return (each denylist entry names the
   change that retired it; `openspec/changes/**` is excluded so a proposal can quote what
   it retires). Doc examples of code-generated formats are marked
   `<!-- gtmux:rendered <id> -->` and compared against the real builder by
   `internal/docs` — `make docs-fix` rewrites them; never hand-copy a rendered line.
   **The boundary is part of the rule:** none of this checks whether prose is TRUE. "The
   `done` wake fires for any session" is a sentence no grep can falsify, and a green gate
   is NOT a reviewed doc — that judgment stays a reviewer's, exactly as before.

**Historical consistency (the spec lifecycle is not optional).** propose →
implement → **sync-specs + archive-change**. The moment a change in
`openspec/changes/` is implemented + merged, ARCHIVE it (same PR, or the very next),
and keep its `tasks.md` checkboxes truthful as you go. Invariant: `specs/` = what IS
built · `changes/` = ONLY truly in-flight work · `changes/archive/` = the audit
trail. An implemented change left in `changes/` (or unchecked tasks over shipped
code) is exactly the drift we are eliminating. **The PR that finishes a change archives
it** with `npx @fission-ai/openspec@2.2.0 archive <id> --yes`, which also applies its
spec delta. Never write "open a PR / wait for CI / merge" as a task: the PR doing the
work can never tick it, and on 2026-10-03 that one line had left 6 merged changes sitting
in `changes/` with their deltas never synced. One feature, one change: implementing a
designed change under a NEW change id orphans the old one (`hq-move-between-macs`).
**Device or live-app acceptance is not a task either.** Archive when the code merges, and
write what was NOT verified (a real iPhone, a live cmux, an iPad build) under an
`## Acceptance` note in `tasks.md` and in the PR. A problem found later is a new fix
change. Holding a merged change open for acceptance kept three shipped features out of
`specs/` for weeks; `specs/` must equal what shipped, verified or not.

**Enforced:** `scripts/check-design.sh` (CI's "design + architecture conformance"
step) runs `openspec validate --specs --strict` (a malformed/broken spec fails the
build like a red test) AND the **command-docs drift check** — every command dispatched
in `internal/app/app.go` must appear in the `AGENTS.md` command list (minus the `HIDDEN`
allowlist), and `docs/cli.md` must not document a command that no longer exists. It
also fails an in-flight change whose tasks are all checked (archive it) and any unchecked
PR/CI/merge step in a `tasks.md`.
Validation only proves the spec is well-formed and the command registry is complete;
the spec-matches-behavior, "worth a curated usage/cli.md entry", and the rest of archive
hygiene (a change whose code merged in a PR that never touched it) stay a **review-gate
checklist** (a reviewer confirms them before squash-merge — they can't be fully automated).

## Review the reader's path

The website publishes the README, user references and every bilingual guide in
`docs/guides/`. Start with a user goal, the steps to try and what success looks
like. Include a way to resolve a common failure or undo a change when useful.
Keep source maps, internal events, schemas and implementation notes in the paired
`docs/design/` pages. Put command details in the CLI reference. When moving a
section, update inbound links in both languages and check the rendered site on
mobile and desktop. A guide should be usable without opening the source tree.
