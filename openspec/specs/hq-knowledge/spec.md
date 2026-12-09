# hq-knowledge Specification

## Purpose

The supervisor's own memory of THIS machine: what it has learned working here, kept as an
append-only ledger with provenance rather than as prose it has to remember.

It is one of three places a rule or a fact can live, and the distinction is what keeps a
lesson from being filed where nobody will receive it:

- the **shipped charter** (`AGENTS.md`, generated from `internal/hq`) belongs to gtmux and
  reaches every machine through a version bump;
- **`LOCAL.md`** belongs to the operator, is never overwritten, and is in context every
  turn — it is how a commander governs their own supervisor without touching code;
- **this ledger** belongs to the machine's supervisor, and is SPENT rather than always
  present: matched entries echo into a dispatch, and the supervisor reads it on purpose.

An entry is promoted for the audience that needs it. `land` without `--ref` carries it
into the operator's local instruction files for `hq`, `machine` or `repo`; a repository
write remains uncommitted. For `everyone`, a person opens the issue and records its URL
with `land --ref`. A person may also carry a local entry themselves and record the ref.

Written up for readers in `docs/design/knowledge-layers.md`.

## Requirements

### Requirement: Knowledge is an append-only ledger of entries with provenance

The knowledge base's authority SHALL be an append-only ledger
(`~/.config/gtmux/hq/knowledge/.ledger.jsonl`): one JSON operation per line, each
carrying a schema version, an operation (`add` / `supersede` / `retire`), a stable
entry id (`<topic>/<slug>` derived from the title), the topic, a single-line
title, an optional markdown body, a timestamp, and PROVENANCE — the event
sequence stamped at write time, an optional sequence range (the distill delta the
entry came from), and, when the entry consumed a capture candidate, that
candidate's key, pane, task, and sequence, inherited rather than discarded.

The LIVE set SHALL fold from the ledger: an `add` makes an entry live, a
`supersede` makes its predecessor dead and the successor live (the predecessor's
operation remains in the ledger — history is the point), and a `retire` makes an
entry dead with a required reason. A malformed ledger line SHALL be skipped, not
fatal.

Bounds SHALL refuse LOUDLY: a multi-line or over-budget title (200 bytes), an
over-budget body (8 KiB), or an over-budget reason (300 bytes) is an error naming
the limit — never a silent truncation, because knowledge is curated content and
truncation corrupts it. An `add` whose id collides with a LIVE entry SHALL be
refused with a message naming the supersede alternative, never merged by guess.

#### Scenario: A capture candidate's provenance survives into the entry

- **WHEN** `gtmux knowledge add --topic pitfalls --title "…" --capture <key>`
  consumes a pending candidate that carried pane `%21`, seq 6650, and a task id
- **THEN** the appended ledger operation records that pane, seq, task, and
  capture key, and the candidate is excluded from the pending view

A supersede gives the rewritten lesson a NEW id, so the folded set SHALL resolve every
`[[link]]` to the entry that is actually there: a link naming a superseded id SHALL read as
its successor, following a chain to its end and stopping on a cycle. A link naming an id
nothing replaced SHALL be left exactly as written, because an unknown name is a placeholder
for an entry not yet written.

Without this a link returns nothing when followed, and returns it QUIETLY — no error, no
empty-result message — so a reader takes the silence for "I have already read this". The
successor is never missing: every supersede records it and the linter computes it in order
to report the link as stale. Reporting it is not the same as using it.

#### Scenario: A supersede keeps the history

- **WHEN** an entry is superseded
- **THEN** the successor is live, the predecessor is absent from the live set, and
  BOTH operations remain readable in the ledger

#### Scenario: A link to a superseded entry reaches its successor

- **WHEN** an entry's body links to an id that has since been superseded
- **THEN** reading that entry gives the successor's id, and the linter has no stale link
  left to report

#### Scenario: A link to a name nothing replaced is untouched

- **WHEN** an entry's body links to an id no entry has ever carried
- **THEN** it is left as written, as the placeholder it is

#### Scenario: An over-budget body refuses loudly

- **WHEN** an `add` is attempted with a body over the budget
- **THEN** the command errors naming the limit and appends nothing

#### Scenario: An id collision names the alternative

- **WHEN** an `add` derives an id equal to a LIVE entry's
- **THEN** it is refused with a message naming `supersede <id>` (or a retitle),
  and nothing is appended

Every live entry SHALL carry three orthogonal fields: a `kind` from the vocabulary
`facts | howto | pitfalls | judgment | decisions`; a `provenance` naming its source
(`correction | recurrence | mined | capture | self`) with a count and last-seen time; and,
once promoted, an `audience` from `hq | machine | repo | everyone`. `topic` SHALL remain
as free tags. A status `hypothesis` SHALL exist for a filed but unverified lead; it
renders in its own section and is never distributed. Records written before this
change SHALL be mapped at read time by a fixed table and flagged by lint until confirmed;
no record is rewritten in place.

#### Scenario: A legacy corrections entry is read

- **WHEN** a v1 record with `topic: corrections` is read
- **THEN** it reads as `kind: judgment`, `provenance: correction`, and lint reports
  "kind assumed at migration" until `knowledge kind` or `supersede` confirms it

#### Scenario: A filed lesson is hit again

- **WHEN** the miner or the correction lexicon matches a live entry's neighbourhood
- **THEN** the entry's provenance count increments and the recurrence is visible on the
  entry, in `lint`, and in the distill brief

### Requirement: Topic files are deterministic renders of the live entries

Each `knowledge/<topic>.md` SHALL be a deterministic render of that topic's live
entries, headed by a gtmux-owned marker naming the ledger as the authority and
the verbs as the edit path. Entries SHALL render in ledger order as bullet lines
(a short body flattened into the bullet; a long body indented beneath it), each
with a provenance footer (id, date, sequence evidence, capture/task/legacy
source). Rendering SHALL be idempotent, and `gtmux knowledge render --check`
SHALL report a projection that no longer matches its render — a hand edit is
DETECTABLE drift, not silently absorbed and not silently overwritten.

#### Scenario: A hand-edited projection is caught, not absorbed

- **WHEN** a rendered topic file is edited by hand and `render --check` runs
- **THEN** the drift is reported with the file named and a nonzero exit; a clean
  tree passes silently

#### Scenario: Rendered entries stay consultable

- **WHEN** a live entry's title or flattened body carries a repo name or goal
  keyword
- **THEN** the dispatch-time knowledge echo matches it exactly as it matched
  hand-written bullets

### Requirement: Existing hand-written topics migrate to legacy on first touch, and consult covers both

The first mutation touching a topic whose file predates the ledger SHALL move
that file VERBATIM to `knowledge/legacy/<topic>.md` and link it from the new
render; a file still byte-equal to its seeded placeholder SHALL be replaced
outright (there is nothing to preserve). Migration SHALL be idempotent — a second
mutation never re-migrates. The dispatch-time knowledge echo SHALL consult the
renders AND the legacy files, so no captured lesson loses reach during the
incremental migration; the distill teaching directs HQ to migrate the legacy
lessons it touches (an ordinary `add` whose provenance names `legacy`), so the
legacy files shrink by use.

#### Scenario: Hand-written content survives byte-for-byte

- **WHEN** the first `add` lands on a topic with 200 KB of hand-written lessons
- **THEN** those bytes are moved unchanged to `legacy/<topic>.md`, the render
  links to it, and a keyword that matched a legacy bullet before the migration
  still matches after

#### Scenario: A placeholder is not worth preserving

- **WHEN** the first `add` lands on a topic whose file equals its seeded
  placeholder
- **THEN** the placeholder is replaced by the render, and no legacy file appears

### Requirement: Knowledge mutations are supervisor verbs, journaled

`gtmux knowledge` SHALL be a public command whose MUTATIONS (`add`, `supersede`,
`retire`, `dismiss`, `render`) are accepted only from the HQ home — the same
cwd-keyed role rule as `gtmux events --ack`, refused loudly elsewhere — because
the quality gate is the supervisor; `list` and `show` SHALL work anywhere.
`dismiss --capture <key> --why` SHALL settle a pending candidate WITH a non-content
ledger operation retaining the original sources and reason: the quality gate's rejections are evidence, not
silence. Every mutation SHALL append one `gtmux:audit:knowledge` journal record
(an audit record under the session-events audit rules: trail, not debt), so the
knowledge base's change history rides the same stream as everything else.

The HQ home SHALL be DISCOVERABLE (`gtmux hq --home`) so that a caller which must
mutate can SATISFY the gate rather than be exempted from it: it runs the verb from the
home the CLI names. This is not a widening — the verb is still judged by cwd, the path is
already printed by every refusal, and one resolver keeps a relocatable (and, on real
machines, symlinked) path from being re-derived by every consumer.

#### Scenario: A worker cannot write knowledge

- **WHEN** `gtmux knowledge add` runs from a directory that is not the HQ home
- **THEN** it is refused with a message naming the home, and neither the ledger
  nor any projection changes

#### Scenario: A surface finds the one directory the gate accepts

- **WHEN** a consumer that is about to mutate runs `gtmux hq --home`
- **THEN** it receives the HQ home path, and a `gtmux knowledge` verb run with that
  directory as its cwd passes the gate exactly as the supervisor's own would
- **AND WHEN** no HQ home exists yet
- **THEN** the path is still printed and the command exits non-zero saying so

#### Scenario: A dismissed candidate leaves a trace

- **WHEN** HQ dismisses a pending candidate with a reason
- **THEN** the candidate is excluded from the pending view, its sources and reason remain
  in a non-content ledger operation, and a `gtmux:audit:knowledge` record carries
  the key and reason

#### Scenario: The KB's change history is a journal query

- **WHEN** an entry is added, superseded, or retired
- **THEN** one `gtmux:audit:knowledge` record per mutation appears in the
  journal, excluded from the consumption debt like every audit record

### Requirement: A charter-level entry is promoted into an export brief, and the loop closes on landing

A LIVE entry SHALL be promotable as charter-level through
`gtmux knowledge promote <id> --why "…" --for <hq|machine|repo:<path>|everyone>`.
The required `why` states the promotion case. The audience names who needs the lesson,
and the PROMOTION BRIEF SHALL be a deterministic, gtmux-owned render under
`knowledge/promotions/` carrying that audience, its ready-to-paste block, the why, the
entry's full provenance and the instruction for landing it. Promotion SHALL NOT dispatch
work or publish anything on its own.
The four audiences replace free-text `--target`; the required audience rule below
continues to apply.

`gtmux knowledge land <id> [--ref "…" --revision <read revision>]` SHALL close a pending promotion. With `--ref`,
the caller records where the lesson already landed (a PR, issue URL, runbook or file),
without asking gtmux to write that carrier. Without `--ref`, gtmux SHALL carry an `hq`
entry into `LOCAL.md`, a `machine` entry into the canonical file and the agents' managed
blocks, or a `repo` entry into that repository's instruction file, then record the ref.
Repository writes SHALL remain uncommitted. `everyone` SHALL require a ref naming the
issue a person opened; gtmux SHALL NOT open or publish an issue itself. Managed-block
writes SHALL keep the hand-edit safeguards in the distribution requirement.

New landing receipts SHALL bind the exact read revision. Manual CLI/API receipts
SHALL require that revision from `show/list/promotions --json` or owner index/detail.
The final locked append SHALL refuse a missing/stale revision even when a precheck
passed. Automatic carry SHALL validate, publish the carrier and append its receipt
under the same knowledge ledger lock; a delayed writer cannot overwrite a newer
carrier or settle a newer same-ID review. Historical unversioned land operations
SHALL keep their existing fold semantics.

Public machine/repository sync, including CLI and doctor callers, SHALL hold the
same ledger lock from reading its snapshot through publication. Already-locked
carry SHALL use internal implementations without recursively acquiring that lock.
An old independent sync SHALL NOT overwrite a newer landed carrier.

LOCAL publication SHALL replace a complete staged private file atomically, syncing
the file before rename and the parent afterwards. Exact historical generated sections
MAY be upgraded; unrelated manual text SHALL survive. Symlinks, read-only leaves,
duplicate markers and hand-edited generated sections SHALL be refused. Pre-publication
failure SHALL preserve the original bytes and permissions; a carrier failure SHALL
leave the promotion pending. A post-publication error MAY leave complete new bytes,
so retry SHALL remain idempotent rather than assume nothing was written.
Identical LOCAL content SHALL still pass durable publication, including directory
sync, before retry can append land. Repeated durability errors SHALL remain pending.

Landing SHALL remove the brief while the ledger keeps the lifecycle; a later `promote`
MAY re-open a landed entry. The write path SHALL refuse promoting a dead or
already-pending entry and landing a dead or never-promoted entry. A SUPERSEDE does not
inherit promotion state: the content changed, so the successor is re-judged. Both
operations remain under the knowledge role gate and journal through
`gtmux:audit:knowledge`.

`gtmux knowledge promotions` SHALL list the pending queue — read-only, open to
anyone — headed by the count and the OLDEST pending age, and topic renders SHALL
badge a promoted-pending entry and a landed one in the provenance footer, so the
state is visible where the lesson lives.

#### Scenario: A promotion produces a carryable brief

- **WHEN** HQ promotes a live entry with a why and `--for repo:<path>`
- **THEN** one brief appears under `knowledge/promotions/` carrying the lesson, the
  why, its audience, the entry's provenance (seqs/capture/task/pane/date), and the
  instruction for writing into that repository — and one `gtmux:audit:knowledge`
  record is journaled

#### Scenario: An everyone brief leaves publication to the person

- **WHEN** an entry is promoted with `--for everyone`
- **THEN** its brief provides the issue prefill and the instruction to record the issue
  URL with `land --ref`; it does not direct the person to edit gtmux's source tree or
  publish anything automatically

#### Scenario: Landing closes the loop

- **WHEN** the lesson lands in its carrier and HQ runs `land <id> --ref "…"` — the
  ref being a PR, an issue URL, or a runbook name alike
- **THEN** the brief is removed, the entry's render badge flips to landed with the
  reference, the pending queue no longer names it, and the ledger still holds both
  operations

#### Scenario: The lifecycle refuses nonsense states

- **WHEN** a promote targets an already-pending entry, or a land targets a
  never-promoted one
- **THEN** the operation is refused loudly and nothing is appended

#### Scenario: A successor is re-judged

- **WHEN** a promoted entry is superseded
- **THEN** the successor carries no promotion state — promoting it again is a fresh
  judgment

`promote` SHALL require `--for <audience>` and SHALL refuse free-text targets. The brief
SHALL contain the ready-to-paste block for that audience. `withdraw <id> --why` SHALL
return a promoted entry to live, journaled. A brief with audience `everyone` SHALL NOT
count toward the overdue floor.

#### Scenario: HQ promoted something the commander decides to keep local

- **WHEN** `knowledge withdraw <id> --why "…"` runs on a promoted entry
- **THEN** the entry is live again, the brief is removed, the withdrawal is journaled,
  and `retire` was not needed

### Requirement: Pending promotions are visible in doctor

`gtmux doctor`'s HQ maintenance section SHALL report the promotions queue: quiet
(OK) when it is empty or every pending brief is younger than the staleness floor,
and FLAGGED with the count and the oldest age once the oldest pending brief has
stood past it — because a promotion nobody carries is exactly the charter-flags rot
this mechanism exists to end, and it is otherwise silent. The distill ritual's
teaching SHALL include checking the queue, so the existing periodic clock keeps it
warm without a new wake class.

#### Scenario: A stale pending promotion is flagged

- **WHEN** a promotion has been pending past the staleness floor
- **THEN** the doctor row is flagged, naming the pending count and the oldest age

#### Scenario: An empty or fresh queue stays quiet

- **WHEN** no promotion is pending, or the oldest is younger than the floor
- **THEN** the row reports OK and nags nobody

### Requirement: The topic vocabulary is extensible through the ledger

The topic vocabulary SHALL be the built-in topics plus every topic DECLARED in
the ledger: `gtmux knowledge topic <name> --desc "…"` appends a `topic`
operation (name + one-line description), a mutation under the knowledge role
gate that journals through `gtmux:audit:knowledge` like every other. A topic
name SHALL be a bounded slug (`[a-z0-9-]`, ≤ 40 bytes) and SHALL refuse —
loudly — a built-in, an already-declared custom, and the reserved names the
directory layout owns (`README`, `legacy`, `promotions`).

One validation over one source SHALL serve every entrance: `gtmux knowledge`
verbs and `gtmux capture` accept exactly the same vocabulary (built-ins,
`environment`, and declared customs — closing the drift where capture accepted
five topics and knowledge six). A declared topic SHALL render immediately
(marker, name, its description as the intro), so the declaration is visible
rather than a silent registry write, and the dispatch-time knowledge echo SHALL
consult every CUSTOM topic alongside the built-in pitfalls/workflows — the
built-in exclusions (accounts, corrections, environment: not dispatch-time
context) stand unchanged. Topic declarations are add-only; removal is deferred
until a real need names it.

#### Scenario: A user's own domain becomes a first-class topic

- **WHEN** HQ declares `gtmux knowledge topic datasets --desc "…"`, a worker runs
  `gtmux capture "… @datasets"`, and HQ accepts the candidate into an entry
- **THEN** the ledger holds the declaration and the entry with its provenance,
  `datasets.md` renders with the description and the lesson, and a later
  dispatch whose repo or goal matches surfaces it in the knowledge echo

#### Scenario: The vocabulary refuses nonsense loudly

- **WHEN** a topic declaration names a built-in, an existing custom, a reserved
  directory name, or an over-long/invalid slug
- **THEN** it is refused with the reason named, and nothing is appended

#### Scenario: Capture and knowledge can no longer disagree

- **WHEN** any topic is judged by `gtmux capture` and by `gtmux knowledge add`
- **THEN** both entrances give the same verdict, from the same vocabulary

### Requirement: The commander can act on knowledge remotely, through a second narrower door

`gtmux serve` SHALL expose the knowledge base to an OWNER-authenticated client, and SHALL
accept only these four mutations: `land` (record a pending promotion's ref), `retire`
(remove a live entry with a reason), `carry` (write a pending local-audience promotion
and land it), and `withdraw` (return a pending promotion to live with a reason).
`carry` SHALL refuse `everyone`: its issue must be opened by a person. A GUEST SHALL be
refused, like every other `/api/hq/*` surface.

The CLI's cwd-keyed HQ-home gate SHALL remain unchanged. The two doors exist for two
different callers: the cwd gate keeps WORKERS out of the quality gate, while the serve
door is the COMMANDER, who may record an external landing or request the local carrier
write. Both doors SHALL journal the same
`gtmux:audit:knowledge` record, so the change history stays one stream regardless of which
door a mutation came through.

`add` and `supersede` SHALL NOT be exposed remotely. They carry prose, and the quality of
the base is the point of having one.

#### Scenario: A guest cannot see or write knowledge

- **WHEN** a client holding a guest token requests any knowledge endpoint
- **THEN** the request is refused `403`, and no entry, title or count is disclosed

#### Scenario: The commander closes a promotion from the phone

- **WHEN** an owner-authenticated client posts `land` for an entry with a pending
  promotion, carrying a ref
- **THEN** the ledger records the landing, the promotion brief is removed, the topic
  render is refreshed, and one `gtmux:audit:knowledge` record is journaled — identically
  to the same verb run from the HQ home

#### Scenario: Landing something that was never promoted is refused

- **WHEN** `land` names an entry with no pending promotion
- **THEN** the request fails with a message saying so, and the ledger is untouched

### Requirement: The knowledge read API separates the index from the entry

The read surface SHALL be two endpoints: an INDEX carrying every live entry's identity,
topic, title, timestamp, promotion state and provenance summary but NOT its body, and a
DETAIL endpoint carrying one entry's body.

The split is a size judgment, not a convenience: a base of a few hundred entries with
bodies is megabytes over a tunnel, while the same index without them is tens of kilobytes.
The index SHALL also report the topic vocabulary with per-topic counts, the pending
promotion count with the age of the oldest, and the pending capture-candidate count — the
three figures that say whether the base is being maintained.

#### Scenario: The index is small enough to poll

- **WHEN** the index is requested for a base of several hundred entries
- **THEN** the response carries every entry's identity and state without bodies

#### Scenario: A base nobody has written to is ordinary

- **WHEN** the index is requested on a machine with no HQ home or an empty ledger
- **THEN** the response is `200` with empty collections and zero counts, not an error

### Requirement: Session transcripts are mined for candidates, LLM-free and incremental

gtmux SHALL run a deterministic miner over the coding agents' session logs on the
machine — Claude Code, Codex, Kimi Code, Antigravity CLI (`agy`), and the transcript gtmux
writes for opencode —
and SHALL emit candidates into the pending-distill spool, tagged `source:
"transcript"`. One conversation model SHALL serve every agent: a reader translates its
agent's envelope into who spoke, what tool ran and what it printed; the judgement lives
once. A reader SHALL claim only what its agent's log was observed to carry (Kimi, Antigravity and
opencode readers claim no tool output, so they yield correction leads only). The miner SHALL never call a model, SHALL never write a knowledge entry,
and SHALL never read a byte it has already read: a per-file byte watermark and a set of
emitted candidate ids live in a ledger under the state dir.

Before judging a line the miner SHALL subtract what the machine wrote: tool results,
harness-injected blocks, gtmux's own wake lines, `gtmux send` payloads (matched against
the audit journal), compaction summaries, slash-command wrappers, and pastes over a
length bound.

Two candidate kinds SHALL exist in v1: a correction-shaped exchange (a typed human line
following an assistant reply, carrying a correction lexicon hit or emphatic punctuation,
with the tail of the assistant text as context) and a recurring tool error (a normalized
error signature seen in two or more distinct sessions, with its count). Both are leads;
precision is the distill pass's job.

#### Scenario: A `gtmux send` payload is not mistaken for the commander

- **WHEN** a worker's log contains a typed line whose normalized head equals the head of a
  `gtmux:audit:send` record
- **THEN** no candidate is emitted for that line, even if it matches the lexicon

#### Scenario: A pass never emits the same candidate twice

- **WHEN** the miner runs a second time over the same logs
- **THEN** it reads only bytes appended since the recorded offsets and emits no candidate
  whose id is already in the ledger

#### Scenario: A known footgun keeps counting after it was filed

- **WHEN** an error signature already emitted appears in a later session
- **THEN** its count and session set in the ledger grow and no new candidate is emitted

### Requirement: Mined candidates ride the existing spool and cadence

Transcript candidates SHALL use the same spool and the same drain verbs as `gtmux
capture` candidates (`knowledge add --capture <key>` / `dismiss --capture <key>`), with
additive fields (`source`, `context`, `session`, `project`, `count`). The miner SHALL run
from the serve slow tick once per `hqWake.mineIntervalHours` (default 24; `0` disables)
only when an HQ home exists, and SHALL raise no wake of its own — the distill spool floor
is the trigger. `gtmux knowledge mine` SHALL run a pass by hand (`--dry-run` lists without
writing, `--since <dur>|all` bounds the correction window, `--status` prints the ledger).

#### Scenario: The sensor respects its interval

- **WHEN** the slow tick fires less than the interval after the last pass
- **THEN** no logs are opened

### Requirement: Knowledge is distributed to the agents who must know it

For audience `machine`, gtmux SHALL render one canonical file under the config dir and
maintain a sentinel-delimited managed block in each supported agent's global instruction
file carrying an INDEX (one entry per record + the canonical path), never the full text. In
that index the title SHALL stand on its own line, with the summary and the entry's id on the
line under it, and a leading copy of the entry's own slug SHALL be dropped from the title. For `repo`, gtmux SHALL maintain the same block, with full text, in the repository's
`AGENTS.md` (or `CLAUDE.md` when only that exists) and SHALL NOT commit. For `everyone`,
gtmux SHALL produce a prefilled issue URL and a copyable brief. Writes SHALL touch only
the inside of the block. `knowledge sync` SHALL refresh every carrier.

#### Scenario: A title that repeats the id it is filed under

- **WHEN** the machine index is rendered for `pitfalls/alias-makes-ops-noop`, whose title
  begins with that same slug
- **THEN** the title is printed without the slug, and the id appears under it beside the
  summary, so the entry can still be looked up

#### Scenario: A user hand-edits inside the block

- **WHEN** the block's content no longer matches its hash
- **THEN** `doctor` reports "knowledge sync: <agent> hand-edited", `sync` refuses to
  overwrite without `--force`, and nothing outside the block is ever touched

#### Scenario: An agent's instruction file does not exist

- **WHEN** the carrier file for a supported agent is absent
- **THEN** `sync` creates it containing only the block, and doctor shows it in sync

### Requirement: The ledger is linted and neighbours are found without a model

`knowledge lint` SHALL report orphans, broken `[[links]]`, near-duplicate entries, stale
entries (superseded-by pending, hypothesis past its floor, promoted past its floor unless
`everyone`), and assumed kinds; it SHALL never edit. It SHALL run inside self-check.
Its findings SHALL label unlinked standalone entries as `info` and similar-pair candidates
as `review`; neither label claims a defect. The self-check summary SHALL call unlinked
entries standalone, while the JSON `orphan` check name remains stable. Links are optional
for a valid entry. Wiki links in either language SHALL be checked and counted as
graph edges, with the language named in findings from an alternate body. Subjective
writing hints, unconfirmed kinds, missing translations, credential-shaped candidates,
and outdated references SHALL carry `review`; broken or ambiguous references and
other concrete maintenance failures SHALL carry `issue`.
`knowledge neighbours` SHALL rank entries by kind then by the shared retrieval's score and
SHALL return ten; `capture --list` SHALL group the pool by neighbourhood; `add` SHALL show
the closest three live entries.

`knowledge lint` SHALL additionally report, from the writing-rules table: a guess presented
as a fact, a title that the body's first sentence restates, and an implementation name
standing as a title.

#### Scenario: Eleven leads are one lesson

- **WHEN** eleven pool candidates share a neighbourhood
- **THEN** `capture --list` shows them as one group with their keys, so a single
  `add --capture k1,…,k11` files them as one entry with every provenance

#### Scenario: A title made of identifiers

- **WHEN** an entry is titled `hqNudge 为 false 时 sourceKey 为空`
- **THEN** the lint names both identifiers, because the reader who most needs the title is
  the one who cannot resolve them yet

#### Scenario: A standalone lesson has no wiki link

- **WHEN** a live knowledge entry has no incoming or outgoing wiki link
- **THEN** lint reports an `orphan` finding with `severity: info` and says links
  are optional; the self-check summary calls it a standalone entry

#### Scenario: Two lessons reuse words but answer different questions

- **WHEN** their text overlap crosses the similarity threshold
- **THEN** lint reports a `near-duplicate` finding with `severity: review` and
  asks HQ to compare facts, provenance, and scope before changing either entry

#### Scenario: The other language carries a wiki reference

- **WHEN** an entry's alternate-language body has a wiki link
- **THEN** lint checks that link for broken or ambiguous targets and counts a
  valid target as a graph edge, identifying the language in any finding

### Requirement: distill never collapses the base

A distill pass SHALL only apply itemized operations (`add`, `supersede`, `retire`,
`dismiss`); it SHALL NOT rewrite a topic or canonical file wholesale, and `supersede`
SHALL keep the superseded text retrievable.

#### Scenario: A merge shortens an entry

- **WHEN** `supersede` replaces an entry with a shorter one
- **THEN** the previous text remains in the ledger and `show <old-id>` returns it

### Requirement: An entry carries its language and may carry the other

Every entry SHALL record the language it was written in; an entry MAY carry an alternate
half (title and body) in the other language, written by HQ — never machine-translated.
Entries written before this rule get their language inferred at read time and marked as
assumed; the ledger is not rewritten.

#### Scenario: Reading in the other language

- **WHEN** a reader whose language is English opens an entry written in Chinese that
  carries an English half
- **THEN** the English title and body are shown
- **AND WHEN** the entry carries no English half
- **THEN** the Chinese is shown with a language tag, and lint counts the entry as monolingual

### Requirement: Each output takes the language its readers have

Outputs SHALL render in the language their readers have: the machine's canonical file,
the agents' instruction blocks, a repository's block and the `LOCAL.md` landing in the
machine's language; the `everyone` brief and its issue prefill in English when an English
half exists.

#### Scenario: Promoting to everyone from a Chinese base

- **WHEN** an entry with an English half is promoted for everyone
- **THEN** the brief and the prefilled issue carry the English half

### Requirement: HQ's scripts live in the ledger's folder and are indexed only by entries

Scripts HQ writes SHALL live under `knowledge/tools/`, and each SHALL be named by a live
`howto` entry that says when to run it; the ledger is the only index of what HQ can do.
The charter SHALL define the HQ home's top level as `AGENTS.md`, `LOCAL.md`, `notes/` and
`knowledge/` and SHALL instruct HQ to move an inherited top-level `tools/` or `designs/`
once. `knowledge lint` SHALL report a script under `knowledge/tools/` that no live entry
names as `orphan-tool`, and an entry naming a `tools/<script>` absent from disk as
`broken-tool`; a base with no tools folder SHALL raise neither. gtmux SHALL NOT move
files itself.

#### Scenario: A script nobody wrote down

- **WHEN** `knowledge/tools/hq-nightwatch.sh` exists and no live entry names it
- **THEN** lint reports `orphan-tool tools/hq-nightwatch.sh`

#### Scenario: An entry pointing at a script that left

- **WHEN** a live entry says "run tools/removed.sh" and no such file is under `knowledge/tools/`
- **THEN** lint reports `broken-tool` on that entry

### Requirement: The commander's own detail is recorded only after they confirm, and stays on the machine

Marking an entry sensitive or removing its sensitive mark SHALL require explicit confirmation.

An entry MAY be marked sensitive (`add`/`supersede --sensitive`, or `sensitive <id>`); every
such write and every unmark (`--off`) SHALL require `--confirmed "<the commander's own words>"`,
stored on the entry. A superseded sensitive entry SHALL pass the mark and the words to its
successor. `promote` SHALL refuse a sensitive entry for any audience but `hq`; `machine.md`
and repo blocks SHALL never render one; the API row SHALL carry `sensitive`. `lint` SHALL
report an entry that reads like a credential (bearer token, `password=`/`token=` value, PEM
key, common vendor key prefixes) without the mark as `unmarked-sensitive`, and SHALL NOT
flag a mere mention of the word. The charter SHALL instruct HQ to show the exact title and
body and get the commander's explicit yes before a sensitive write, never from a worker's
capture or a wake, and to keep other people's secrets out entirely.

#### Scenario: Recording an account the commander asked to keep

- **WHEN** HQ runs `add --topic accounts --sensitive --confirmed "可以，记下"` after showing the entry
- **THEN** the entry is live, marked sensitive with those words, and `promote --for machine`
  on it is refused while `--for hq` is allowed

#### Scenario: A credential written without asking

- **WHEN** a live entry carries `token=abcdef123456` and no sensitive mark
- **THEN** lint reports `unmarked-sensitive` on it, and an entry that only says "reset your
  password" is not reported

### Requirement: The writing rules are one table, and every reader takes it from there

gtmux SHALL carry the rules for how a knowledge entry reads as a single table in the code.
Each rule SHALL state its number, what to do in one line, why, and a before-and-after pair
of real sentences, in both English and Chinese, each half written for that language's
reader rather than translated.

Each rule SHALL declare whether it is mechanical (a matcher can find it) or a judgement
(only a reader can settle it), and, for a mechanical rule, whether one sighting is enough
(strong) or whether it counts only alongside another (weak).

`gtmux knowledge style` SHALL print the table, and `--json` SHALL give it structured for an
agent. The lint SHALL take its mechanical rules from the same table, and the seeded playbook
SHALL point at the command rather than restate the rules.

#### Scenario: The lint and the playbook cannot disagree

- **WHEN** a rule's wording or tier changes in the table
- **THEN** `gtmux knowledge style`, `gtmux knowledge lint` and the playbook's pointer all
  reflect that one edit, because none of them holds a second copy

#### Scenario: An agent asks what the rules are before writing

- **WHEN** an agent runs `gtmux knowledge style --json`
- **THEN** it gets every rule with its tier, its one-line instruction and its example pair

### Requirement: Plain language never costs an agent what it needs to comply

The rules SHALL state that everything executable stays verbatim: commands, paths,
thresholds, ids, error text, dates, numbers and the commander's own words. A rewrite SHALL
change the saying and never the fact.

The rules SHALL state that an entry says who, where, what happened and what to do, so that
an entry can be acted on and not only understood.

The `ai-voice` check SHALL continue to read prose only, skipping fenced and inline code,
indented blocks, table rows and quoted spans.

#### Scenario: A pitfall entry carrying a command

- **WHEN** an entry's body quotes `command rm -f <path>` inside backticks
- **THEN** no check reads it, and no rule asks for it to be reworded

### Requirement: One retrieval answers every question asked of the base

gtmux SHALL have exactly one implementation of what it means for a piece of text to match a
knowledge entry: one tokenizer, one set of corpus statistics, one score. `knowledge
neighbours`, `knowledge search`, the entries `add` shows before it writes, and the echo
printed at dispatch SHALL all use it.

Scoring SHALL weight a shared token by how rare it is across the live base, so that a token
two entries share counts for more when few other entries carry it.

The tokenizer SHALL work in both languages: ASCII words, and CJK character bigrams for text
that has no spaces.

#### Scenario: A rare word outranks a common one

- **WHEN** two entries each share one token with the query, one token carried by most of
  the base and one carried by a handful of entries
- **THEN** the entry sharing the rare token ranks higher

#### Scenario: No second opinion about what a match is

- **WHEN** a caller inside the knowledge package needs to find related entries
- **THEN** it calls the shared retrieval, and no caller keeps its own tokenizer or its own
  matching rule

### Requirement: The base can be asked a question in words

`gtmux knowledge search "<text>"` SHALL rank live entries against that text and print them
with their id, kind and title, `--json` for a structured answer, and SHALL accept `--topic`
and `--kind` to narrow the search. It SHALL read the ledger and SHALL work from any
directory.

#### Scenario: A question in Chinese

- **WHEN** HQ runs `gtmux knowledge search "手机配对超时"`
- **THEN** the entries about pairing timeouts rank first, because the tokenizer splits CJK
  text that carries no spaces

### Requirement: Knowledge reaches the moment work starts

At dispatch, gtmux SHALL print the live entries that match the target repository and the
goal, ranked by the shared retrieval rather than by substring, so that a goal written in
Chinese returns hits. The echo SHALL cover `pitfalls`, `workflows`, `best-practices` and
every declared custom topic, and SHALL NOT cover `accounts`, `corrections` or
`environment`. It SHALL stay capped at a few lines, SHALL be advisory, and SHALL print
nothing when nothing matches.

#### Scenario: A goal with no spaces in it

- **WHEN** HQ spawns work with the goal `修复手机端配对超时`
- **THEN** the pairing entries are echoed, where a substring match over the same goal
  returned nothing

#### Scenario: A topic kept out of the echo

- **WHEN** an entry under `corrections` matches the goal's words
- **THEN** it is not echoed, because a correction is not dispatch-time context

### Requirement: Ambiguous bare knowledge links are reported

The knowledge linter SHALL resolve exact entry IDs before bare slugs. If a bare
slug matches multiple live entries, it SHALL report `ambiguous-link` and SHALL
NOT assign the reference to an arbitrary entry.

#### Scenario: Two topics share one slug

- **WHEN** `pitfalls/shared` and `corrections/shared` are live and a body links to `[[shared]]`
- **THEN** lint reports an ambiguous link, while `[[pitfalls/shared]]` resolves exactly

### Requirement: Candidate settlement preserves evidence and pending work

Every newly recorded candidate SHALL have a stable identity and a digest of its retained
payload. Acceptance and dismissal SHALL append a ledger operation carrying every selected
candidate's original retained text, context and available metadata, with a disposition,
operation ID and dismissal reason where applicable. Unknown source positions SHALL remain
unknown. Legacy candidates SHALL receive deterministic read-time identities without
rewriting their content.

Selection and settlement SHALL serialize across processes. A candidate SHALL leave the
pending view only after a ledger operation settles its identity. A failure before commit
SHALL preserve both the prior ledger and pending work. A later candidate sharing a family
key SHALL remain pending. Dismissals SHALL NOT create live knowledge entries.

#### Scenario: Validation or write fails after selecting candidates
- **WHEN** acceptance cannot commit its ledger operation
- **THEN** all selected candidates remain pending, their original evidence is readable,
  and the command reports a correlated uncommitted failure

#### Scenario: The commit succeeds but rendering fails
- **WHEN** a candidate settlement is committed and its derived view cannot refresh
- **THEN** the receipt and sources remain committed, the candidate is settled exactly once,
  and the error names the committed operation and the repair command

#### Scenario: A source family recurs after settlement
- **WHEN** a new candidate has the key of an already settled candidate
- **THEN** only the previously settled identity is excluded from the pending view

### Requirement: Source evidence is available without automatic distribution

Entry detail reads and `knowledge show --json` SHALL expose retained source snapshots.
`knowledge receipts [--capture <key>] [--json]` SHALL read committed accepted/dismissed
settlements, including operation IDs, reasons and sources, from any directory. Supersede
SHALL preserve source lineage. Source excerpts SHALL NOT appear in the index, generated
carriers or public promotion briefs. Existing sensitive-entry restrictions SHALL hold.

#### Scenario: Reviewing a dismissed line
- **WHEN** a reader asks for receipts for its capture key
- **THEN** the original retained candidate and dismissal reason are available even after
  the pending view no longer lists it

### Requirement: Future desktop learning consent
Mining SHALL require HQ and independent knowledge consent before reading a verified desktop conversation. All content records SHALL respect the current consent time. A new consent interval SHALL reset content carry and offsets; incremental processing SHALL preserve verified session identity.

#### Scenario: No consent
- **WHEN** HQ follow alone is enabled
- **THEN** no desktop content is mined

#### Scenario: Future content
- **WHEN** knowledge is enabled after existing conversation activity
- **THEN** only later activity can generate candidates with the correct session ID

#### Scenario: Revocation
- **WHEN** the owner stops follow or knowledge capture
- **THEN** subsequent passes do not mine the conversation and existing records remain

### Requirement: Knowledge management explains recorded use without internal terminology

Mac and mobile SHALL show recorded use and processing state without opening settings. Ordinary entries SHALL show HQ reference, distinct from standing HQ rules. Unknown legacy audiences SHALL remain unknown. Application records SHALL NOT imply agent loading or product releases. Metadata SHALL be localized, retaining custom keys. IDs and destinations SHALL be available in a compact disclosure. Pending actions SHALL refuse duplicate submission.

#### Scenario: An ordinary entry is read without opening settings
- **WHEN** the reader opens an entry with no audience or application history
- **THEN** HQ reference and its on-demand meaning are visible, without opening an audience dialog

#### Scenario: A plan is not evidence of loading
- **WHEN** a local-agent plan is pending or its application was recorded
- **THEN** the interface distinguishes these states and does not claim running agents loaded the content

#### Scenario: A reader completes a non-removal action
- **WHEN** a plan, instruction write or result record succeeds
- **THEN** the entry remains open for its next step or updated record, while retirement returns to the index

#### Scenario: A phone write is already in progress
- **WHEN** the submit action is triggered again before its first request completes
- **THEN** only one mutation is sent and the interface shows processing until completion or failure

### Requirement: Action-scoped consultation is bounded and read-only

The CLI SHALL offer structured consult results with stable entry/revision/card identities, applicability reasons and a conservative token estimate. Sensitive/accounts, hypotheses, wrong scope/tool versions and unreviewed/expired cards SHALL NOT be automatically selected. Whole cards including exceptions SHALL fit 1–2000 estimated tokens and at most six cards. Applicable protected omissions SHALL be reported. Unscoped legacy content SHALL require explicit HQ investigation. Consultation SHALL NOT increment hits or usage.

#### Scenario: A protected card exceeds the budget
- **WHEN** an applicable protected action card cannot fit
- **THEN** the result reports missing_required rather than truncating its conditions or claiming coverage

### Requirement: Markdown edits use a shared revision-checked transaction

The CLI SHALL export eligible entries to a project-owned local vault and produce inert review proposals. Generated identity properties SHALL be checked; renames preserve identity, missing files do not retire entries, duplicate IDs/symlinks/conflicting edits are refused or reported. Initial export SHALL require an empty directory. A refresh SHALL preserve unapplied edits and recover an interrupted note/baseline update. Each note and baseline SHALL be published atomically as a complete private file; a read-only destination SHALL be refused. External editors do not participate in the ledger lock, so refresh SHALL be documented as requiring no concurrent edit of the same file. Excluded previously exported content SHALL require explicit local-copy handling.

HQ/owner apply SHALL validate all 1–25 changes before a single atomic ledger append, check each base revision, keep ID/recurrence/sources/hypothesis state, and make identical retry idempotent. Review reasons/evidence SHALL survive. Ordinary review SHALL NOT retire corrections, promoted rules or protected cards, remove protection, or change an existing card's scope. A prose edit without a replacement card SHALL invalidate old card confidence. Distribution intent SHALL reopen landing; old landing SHALL NOT certify revised content. Exact historical LOCAL sections MAY be updated; manual edits SHALL be preserved with a conflict.

#### Scenario: One change in a batch is stale
- **WHEN** any change's base revision no longer matches
- **THEN** no change in that batch is committed

#### Scenario: The file was removed in the editor
- **WHEN** a tracked Markdown file is missing
- **THEN** diff reports it without proposing retirement

### Requirement: Review revisions preserve omitted alternate text

A review `revise` SHALL preserve the live predecessor's alternate language, title and body exactly when `alt` is omitted or null. A complete `alt` object SHALL replace that half in the same digest/CAS-checked atomic transaction; the alternate language, required single-line title and normal content bounds SHALL be validated before any batch append. Alternate updates on `retire` SHALL be rejected. Omission/null SHALL NOT request deletion. Review SHALL NOT invent translations or claim retained text is semantically synchronized with revised source.

New review preparation SHALL explicitly record the retained or replaced alternate. Replay SHALL use the serialized value and SHALL NOT inherit an omitted alternate from a predecessor. Historical reviewed omissions SHALL retain their original reset semantics without restoring old translations or rewriting history. Explicit ledger alternate clears, ordinary supersede resets and dead predecessors SHALL NOT resurrect old alternate text. Ordinary supersede SHALL retain its separate reset behavior. Existing sources, hit history, privacy, audience, card protection, distribution reopening and idempotency SHALL remain in force.

#### Scenario: Revising Chinese while retaining English
- **WHEN** a reviewed revision changes the source prose without providing an alternate
- **THEN** its prepared and appended operation and live readers retain the existing English bytes without claiming the translation has been checked

#### Scenario: Updating both languages with one review
- **WHEN** a revision supplies a valid complete alternate object
- **THEN** both halves change atomically and an invalid alternate prevents the entire batch from committing

#### Scenario: Replaying a cleared alternate
- **WHEN** a live predecessor has no alternate after an explicit ledger clear or ordinary supersede reset
- **THEN** a later reviewed omission remains monolingual

#### Scenario: Reading a historical reviewed omission
- **WHEN** an old bilingual add is followed by a historical reviewed supersede without an alternate
- **THEN** replay and public entry reads retain the cleared alternate and an English reader falls back to the revised Chinese, without a new write or implicit translation restoration

### Requirement: Use reports do not become recurrence or causal evidence

Explicit CLI usage receipts SHALL be labeled self_report, store hashed task/plan keys and item revisions/card hashes, distinguish retrieved/shown/adopted/outcome, deduplicate retries and exclude audit activity. Evaluation SHALL be separate. Summaries SHALL NOT infer causal reuse or non-use from missing records. An 8 MiB storage ceiling SHALL require explicit archival rather than silently deleting history.

#### Scenario: A reported outcome succeeded
- **WHEN** a caller reports success
- **THEN** the summary reports a self-reported stage, not proof of a knowledge-caused improvement or a hit

### Requirement: Dreaming reuses the existing review executor

The read-only dream plan command SHALL prepare bounded evidence packets for the existing HQ distill executor without reading native conversations, invoking a model, spending tokens or advancing queue state. Packets SHALL include base revisions, review reasons, protected status, deterministic identity and separate input/billed-generation allowances. Unknown reported usage SHALL prevent a can_start recommendation. Completed identical revisions MAY be excluded through supplied progress. Low hit counts SHALL NOT be deletion evidence. Budget figures SHALL explicitly remain advisory until an executor reserves and reconciles provider usage.

#### Scenario: Usage cannot be verified by the caller
- **WHEN** usage_known is false
- **THEN** the packet remains readable but can_start is false and no model is launched

### Requirement: HQ instructions connect consultation and review to existing work

Both shipped HQ language seeds SHALL teach consultation before advice or goal construction, applicable whole-card transfer with IDs/revisions, and resolution of protected omissions. A retrieval miss SHALL NOT itself justify capture. Admission SHALL require information gain, evidence, scope and a reusable action; a user correction or rare costly failure need not recur to qualify. Recurrence SHALL NOT alone prove failed delivery or non-use.

Existing distill wakes SHALL be the review opportunity without a new scheduler. The seed SHALL teach fixed-version dream packets, project-owned progress, shared check/apply proposals and truthful completion receipts. The CLI execution route SHALL disclose unknown token usage and use separate call/time/retry limits; it SHALL NOT claim in-flight token or billing enforcement. The seed version SHALL advance for adoption by existing homes; changing source SHALL NOT itself reseed an active home.

#### Scenario: Consultation finds no applicable knowledge
- **WHEN** HQ finds no applicable entry before writing a goal
- **THEN** it may continue without knowledge and admits a later candidate only if the evidence and reuse gate is met

#### Scenario: A previous review finished with no entry changes
- **WHEN** HQ considers the same unchanged revision again
- **THEN** supplied review progress can skip it without inventing a hit, a new learning pass or a provider budget reservation

### Requirement: Dreaming execution has durable item checkpoints

Existing distill wakes SHALL be the opportunity for HQ-selected Codex/Claude CLI execution without a new scheduler. HQ SHALL explicitly supply agent, model, reasoning effort if desired, reason and timeout. The core SHALL persist a fixed-version packet and each start/result in one private atomic, integrity-checked managed journal, separate from knowledge and recurrence. Completed items SHALL not run again on resume. List/status/history/proposal SHALL be read-only. Current audience and memory metadata SHALL accompany the evidence.

#### Scenario: Controller disappears after a start
- **WHEN** a resumed run has a start without a durable result
- **THEN** record interrupted/unknown usage, charge its timeout conservatively and return without another model call
- **AND** HQ must inspect and verify prior process termination before explicit continuation; other runs cannot bypass the unresolved attempt

#### Scenario: A reviewed item fails repeatedly
- **WHEN** three attempts have failed
- **THEN** further calls for that item are refused; HQ may record an explained defer and continue remaining items without erasing history/cost

### Requirement: CLI review is bounded and produces inert proposals

Execution SHALL serialize runners and bound call count, per-call/run/shared-week time, output size and attempts. Pilot/bootstrap reported token thresholds SHALL accumulate across packets over the retained lifetime; routine SHALL count the current UTC week. Unknown usage SHALL remain explicit. CLI receipts SHALL not be represented as verified billing or an in-flight token cap. Active source changes/private reclassification SHALL invalidate results. Model-cited evidence SHALL be allowlisted to the packet/frozen revision. A model-only review SHALL not claim supported/current verification. Outputs SHALL require the existing review check/apply flow. No model-induced KB writes, native transcript collection, pane actions or auto-escalation SHALL occur.

#### Scenario: Process exits zero without a terminal result
- **WHEN** no supported terminal result is observed, or tool events appear
- **THEN** execution fails and retains an unknown or reported usage receipt; it cannot create an accepted decision

#### Scenario: CLI usage is unavailable
- **WHEN** a valid decision has no token receipt
- **THEN** retain the decision with unknown usage, preserve hard operational bounds and do not invent zero cost

#### Scenario: Journal reaches its bounded capacity
- **WHEN** another safe durable receipt cannot fit, or the journal is corrupted
- **THEN** refuse execution and preserve history; never prune it to reset progress or budget

This iteration exposes the workflow through CLI and versioned HQ instructions. HTTP, desktop, mobile and browser consumers retain existing knowledge views; no model-execution endpoint or UI control is implied.

### Requirement: Explicit allowance extensions retain original history

The existing HQ writer MAY increase a run's absolute call/time ceilings with a nonempty decision reason. Extension SHALL append an event under the existing lock, retain the original plan and all consumed/unknown usage, and launch no model. Limits SHALL only increase within 60 calls and 14400 seconds. Identical retries SHALL be idempotent; unresolved active attempts and increases for completed packets SHALL be refused. Per-item retry and shared weekly/token guards SHALL remain unchanged.

#### Scenario: User adds allowance after an exhausted run
- **WHEN** the authorized writer extends a paused run and explicitly resumes it
- **THEN** completed items are skipped and prior failures/costs remain in that same run
- **AND** changing the allowance cannot reset global or item retry counters

### Requirement: Revisions retain existing source origins

Ordinary supersede and reviewed revise SHALL retain omitted `seq_range`, `seqs`, `capture`, `pane`, `task`, `legacy` and `migration` from the named live predecessor in the appended operation and live projection. Replay SHALL apply the same inheritance without rewriting history or searching dead revisions. Explicit nonzero successor references SHALL take precedence; a legacy origin SHALL remain true. Structured sources SHALL continue to merge by candidate ID. The mutation event `seq` and current candidate receipt SHALL remain distinct from inherited origins. Existing digest/CAS, atomicity, idempotency, hit history, privacy, audience and stale-translation rules SHALL remain in force.

#### Scenario: A reviewed prose change has only a legacy origin reference
- **WHEN** the current revision has a sequence range or a sequence list and capture, without structured sources
- **THEN** review check remains read-only and apply retains that origin in the new operation, latest show and rendered footer
- **AND** the new operation uses its current event watermark, review evidence and identity

#### Scenario: Ordinary supersede consumes new evidence
- **WHEN** a successor supplies a new capture while the live predecessor has existing origins and structured sources
- **THEN** explicit new capture references win and omitted origin fields survive alongside merged structured sources
- **AND** only the newly consumed candidates receive a new acceptance receipt and add observations

#### Scenario: A retry follows newer observations
- **WHEN** the same review proposal is retried after a subsequent hit
- **THEN** the retry appends nothing and preserves the current observation count and time
- **AND** an unrelated updated entry is unchanged and a stale different proposal still conflicts

### Requirement: Sensitive and hypothesis entries never leak through machine renders or dispatch echo
The knowledge engine SHALL exclude `Sensitive` entries from `machine.md` renders (`renderMachine`) and SHALL refuse marking any entry with a non-HQ audience (`machine`, `repo`, or `everyone`) as `Sensitive` until it has been withdrawn, whether pending or already landed. Dispatch-time matching (`MatchKnowledge`) SHALL exclude both `Sensitive` and `StatusHypothesis` entries.

#### Scenario: Already-landed machine entry cannot be marked sensitive without withdraw
- **WHEN** an entry landed with audience `machine` is passed to `gtmux knowledge sensitive <id> --confirmed "…"`
- **THEN** the command refuses and instructs the caller to run `gtmux knowledge withdraw <id> --why …` first
- **AND** `renderMachine` omits any `Sensitive` entry even if present in historical state

#### Scenario: Dispatch echo skips sensitive and hypothesis entries
- **WHEN** `MatchKnowledge` matches a dispatch goal against a base containing `Sensitive` and `StatusHypothesis` entries
- **THEN** neither `Sensitive` nor `StatusHypothesis` entries appear in the echo output

### Requirement: CLI authoring supports structured memory scope and compact legacy consult cards
`gtmux knowledge add` and `gtmux knowledge supersede` SHALL accept `--scope`, `--project`, `--summary`, and `--actions` flags to author a validated `MemoryRule`. `Consult` SHALL render legacy entries (`Memory == nil`) as bounded summary cards pointing to `gtmux knowledge show <id>` when abbreviated, while keeping structured `MemoryRule` cards and `Exceptions` untruncated.

#### Scenario: CLI-authored scoped entry is directly consultable
- **WHEN** HQ runs `gtmux knowledge add --topic workflows --title "…" --scope project --project /repo/a --summary "…" --actions release`
- **THEN** `gtmux knowledge consult --project /repo/a --action release` returns the entry for `/repo/a` and excludes it for `/repo/b`

#### Scenario: Long legacy entry fits within default consult budget
- **WHEN** a legacy `machine`-audience entry with a 3,000-character body matches a `Consult` query with default budget 1,200
- **THEN** `Consult` returns a bounded summary card naming `gtmux knowledge show <id>` within budget instead of dropping it for budget overflow

### Requirement: Knowledge index preserves custom topic descriptions and accepts HQ-subtree writes
`KnowledgeIndex` SHALL populate each custom topic's `Desc` from `t.Title`. HQ write mutations SHALL be accepted from `state.HQHome()` and any subdirectory beneath it. `gtmux knowledge list` SHALL support `--summary` to omit full entry bodies and source lists in JSON output.

#### Scenario: Custom topic description is preserved in KnowledgeIndex
- **WHEN** a custom topic is declared with `gtmux knowledge topic release --desc "Release checklists"`
- **THEN** `KnowledgeIndex` populates `Topics[].Desc` with `"Release checklists"`

#### Scenario: HQ mutation succeeds from an HQ subdirectory
- **WHEN** HQ executes a knowledge mutation with working directory `<HQHome>/notes`
- **THEN** the HQ role gate accepts the write just as it does from `<HQHome>`

### Requirement: Knowledge HTTP API and clients support conditional polling and virtualized lists
`GET /api/hq/knowledge` SHALL return `Cache-Control: no-store`, support `ETag` / `If-None-Match` (`304 Not Modified`), support gzip encoding when requested, and support optional `q`, `topic`, and `kind` query filters. Mobile clients SHALL send `If-None-Match` and virtualize long knowledge entry lists; macOS menu-bar polling SHALL use `knowledge list --summary --json` and load entry bodies on demand.

#### Scenario: Conditional knowledge poll returns 304 Not Modified when unchanged
- **WHEN** a client requests `GET /api/hq/knowledge` with `If-None-Match` matching the current `ETag`
- **THEN** the server responds `304 Not Modified` with `Cache-Control: no-store` and no response body

#### Scenario: Filtered knowledge query narrows returned entries
- **WHEN** a client requests `GET /api/hq/knowledge?topic=pitfalls&q=alias`
- **THEN** the server returns only matching entries within `pitfalls` while keeping the standard `KnowledgeIndexPayload` shape

### Requirement: LOCAL.md landing replaces superseded ancestor sections in place
When landing an `hq`-audience entry whose `supersede` created a new ID, `carryIntoLocal` MUST walk the ledger's `supersedes` chain to find any existing ancestor marker in `LOCAL.md`. An untouched ledger-reproducible ancestor section MUST be replaced in place by the successor section; a hand-edited or duplicated ancestor section MUST be refused without overwriting operator text.

#### Scenario: Superseded HQ entry replaces its ancestor block in LOCAL.md
- **WHEN** `pitfalls/old-rule` is landed into `LOCAL.md`, then superseded as `pitfalls/new-rule` and landed for `hq`
- **THEN** `LOCAL.md` contains only the `pitfalls/new-rule` section and marker, and no longer contains the `pitfalls/old-rule` section or marker

#### Scenario: Hand-edited superseded ancestor block is refused safely
- **WHEN** `pitfalls/old-rule` in `LOCAL.md` is edited by hand, then superseded as `pitfalls/new-rule` and landed for `hq`
- **THEN** landing returns a conflict error naming `pitfalls/old-rule` and leaves `LOCAL.md` unchanged

### Requirement: Lint and doctor warn when carrier charters exceed size budget
`gtmux knowledge lint` and `gtmux doctor` MUST enforce a 24 KiB soft budget (`CarrierBudgetBytes`) on always-loaded carrier files (`LOCAL.md` and `machine.md`). `lint` MUST emit a `carrier-budget` (`review`) finding for each carrier exceeding the budget, and `gtmux doctor` MUST report `LOCAL.md` size and flag a recommendation when `LOCAL.md` exceeds 24 KiB.

#### Scenario: Oversized LOCAL.md triggers lint finding and doctor warning
- **WHEN** `LOCAL.md` exceeds 24 KiB on disk
- **THEN** `gtmux knowledge lint` includes a `carrier-budget` review finding for `LOCAL.md` and `gtmux doctor` flags the `HQ local charter` row with a recommendation

### Requirement: Sensitive knowledge entries are encrypted at rest across operating systems

The ledger SHALL encrypt `Body` and `Alt.Body` of sensitive entries at rest using cgo-free `age` X25519 (`body_enc`), clearing plaintext bodies before persisting to `.ledger.jsonl` and redacting them in rendered topic `.md` files (`0600`). OS key custody SHALL live in platform adapters (`GTMUX_KB_KEY` override, macOS Keychain or Linux Secret Service when available, with automatic `0600` key-file fallback). Normal index, search, consult, and lint reads SHALL NOT touch the private key.

#### Scenario: Sensitive entry written via CLI is encrypted at rest and redacted on render

- **WHEN** HQ runs `gtmux knowledge add --topic accounts --title "prod-ssh" --body-file - --sensitive --confirmed "yes"`
- **THEN** `.ledger.jsonl` stores `body_enc` with no plaintext secret body, `accounts.md` (`0600`) renders a lock placeholder instead of the body, `gtmux knowledge show` hides the body by default, and `gtmux knowledge show --reveal` decrypts and prints the original body

#### Scenario: Vault lifecycle commands manage key custody and migrate legacy plaintext secrets

- **WHEN** an operator runs `gtmux knowledge vault status`, `export-key`, `import-key`, and `encrypt`
- **THEN** `status` reports the active backend and encrypted/unencrypted sensitive counts, `export-key` and `import-key` transfer the `age` identity across machines without passing secrets in argv, and `encrypt` atomically encrypts existing plaintext sensitive entries in `.ledger.jsonl`

#### Scenario: Doctor reports sensitive vault health

- **WHEN** `gtmux doctor` inspects an HQ home with sensitive entries
- **THEN** the HQ section reports whether the sensitive vault key is ready and whether any sensitive entries remain unencrypted

### Requirement: Self-built tools and scoped knowledge surface proactively at consult and spawn

`ConsultItem` SHALL expose normalized `knowledge/tools/<script>` references and include them in compact cards, prioritizing tool-linked `howto` entries for diagnostic and dispatch queries. `gtmux spawn` preflight SHALL prefer `Consult` over legacy echo, and `gtmux spawn --inject-kb` SHALL attach bounded non-sensitive, non-hypothesis cards (at most 3 cards, 300 tokens) to the worker goal.

#### Scenario: Consult surfaces HQ self-built tool paths on diagnostic queries

- **WHEN** `gtmux knowledge consult` runs for a diagnostic query matching a `howto` entry that references `tools/sys-check.sh`
- **THEN** the returned `ConsultItem` includes `knowledge/tools/sys-check.sh` in `tools` and the rendered card names the script path

#### Scenario: Spawn --inject-kb attaches bounded non-sensitive cards only

- **WHEN** `gtmux spawn --inject-kb` prepares a worker payload in a repo that has scoped project rules alongside sensitive and hypothesis entries
- **THEN** the payload appends at most 3 non-sensitive, non-hypothesis cards within 300 estimated tokens and excludes sensitive, `accounts`, and hypothesis entries

### Requirement: Lint surfaces escalation signals cleanly while miner and compaction curb noise

`Lint` SHALL flag recurring entries as `escalation-due` (`review`) at `hits >= 3` unpromoted or `hits >= 6` promoted, and exempt `accounts` and sensitive entries from `monolingual`. CLI `lint` SHALL summarize `orphan`, `monolingual`, and `assumed-kind` by default unless `--detail` is set. `mine` SHALL filter generic shell/runtime errors, and `knowledge compact` SHALL prune settled spool lines.

#### Scenario: Lint flags escalation-due and exempts accounts from monolingual

- **WHEN** `Lint` inspects a base with a recurring unpromoted pitfall (`hits >= 3`) and a monolingual sensitive `accounts` entry
- **THEN** `Lint` reports `escalation-due` (`review`) for the pitfall and emits no `monolingual` finding for the `accounts` entry

#### Scenario: Miner denylist filters generic shell and Python runtime noise

- **WHEN** transcript mining scans tool output containing `AttributeError`, `JSONDecodeError`, or `ls: foo: No such file or directory`
- **THEN** no recurring-error candidate is emitted for those lines

#### Scenario: Knowledge compact prunes settled candidates while preserving pending ones

- **WHEN** HQ runs `gtmux knowledge compact` after settling some candidates in `.ledger.jsonl`
- **THEN** `.pending-distill.jsonl` retains all unsettled candidates verbatim and removes only candidates already settled in the ledger

### Requirement: Vault backup and restore protect recovery keys across machines

`gtmux knowledge vault backup` SHALL support passphrase-encrypted armored `age` scrypt bundles (`--file`, `0600`), silent clipboard handoff (`--copy` with hash-checked auto-clear), and stdin-only password-manager CLI handoff (`--to 1password|pass`), recording non-secret metadata in `.vault-meta.json`. `gtmux knowledge vault restore` SHALL restore encrypted bundles, raw keys, or `--from-clipboard` into the local keystore.

#### Scenario: Passphrase-encrypted recovery bundle backs up and restores across hosts

- **WHEN** an operator runs `gtmux knowledge vault backup --file <bundle.age> --passphrase-file <pw>` on host A and `gtmux knowledge vault restore <bundle.age> --passphrase-file <pw>` on host B with the copied encrypted ledger
- **THEN** `<bundle.age>` is written `0600` in armored `age` format containing no plaintext `AGE-SECRET-KEY-1`, `vault status` on host A records the backup metadata, wrong passphrases fail cleanly on host B, and the right passphrase imports the key into host B's keystore so encrypted entries decrypt

#### Scenario: Silent clipboard backup never prints plaintext and hash-checked clear preserves new clipboard content

- **WHEN** an operator runs `gtmux knowledge vault backup --copy --no-open`
- **THEN** stdout and stderr contain no `AGE-SECRET-KEY-1`, the clipboard receives the recovery key, a hash-checked clear task is scheduled carrying only the SHA-256 hash, clearing wipes the clipboard when unchanged, and clearing leaves the clipboard untouched if the operator copied different text afterward

#### Scenario: Clipboard restore imports key and immediately clears the clipboard

- **WHEN** an operator runs `gtmux knowledge vault restore --from-clipboard` on a host while the clipboard holds an `AGE-SECRET-KEY-1...` recovery key
- **THEN** the key is imported into the local keystore and the clipboard is cleared immediately

#### Scenario: Password-manager handoff sends recovery key via stdin only

- **WHEN** an operator runs `gtmux knowledge vault backup --to 1password` or `--to pass`
- **THEN** the recovery key is passed strictly over stdin to the external CLI and never appears in argv, and `.vault-meta.json` records the backup method and timestamp

### Requirement: Knowledge index search matches plaintext entry bodies

`GET /api/hq/knowledge?q=<query>` SHALL match live entries whose metadata OR plaintext body (`body` / `alt_body`) contains all whitespace-separated case-insensitive query terms. Encrypted vault-locked entries SHALL NOT be decrypted during search.

#### Scenario: Body-only keyword query returns matching entry
- **WHEN** a live entry's title does not contain `reconcile-flag` but its body contains `reconcile-flag`
- **THEN** `GET /api/hq/knowledge?q=reconcile-flag` includes that entry in `entries`

### Requirement: Knowledge index exposes bounded pending candidate summaries

`KnowledgeIndexPayload` SHALL include an optional `candidate_items` array with up to 20 newest pending capture candidates (`key`, `topic`, `lesson`, `source`, `pane`, `at`), preserving compatibility with clients that read only `candidates.pending`.

#### Scenario: Pending candidate summaries ride on the index payload
- **WHEN** pending capture candidates exist in `.pending-distill.jsonl`
- **THEN** `KnowledgeIndexPayload.candidate_items` contains each pending candidate's key, topic, lesson, and timestamp

### Requirement: Mobile Knowledge list separates metadata badges and supports hits, filters, and topic search

The mobile Knowledge sheet SHALL separate fixed search/filter chrome with a bottom divider, render language tags (`ZH`/`EN`) in metadata instead of inline title brackets, omit default `HQ reference` boilerplate while displaying `×<hits>` when `hits >= 2`, humanize unknown kebab-case topic display names, and provide `Recent`/`Most used` sorting, filter chips, in-topic search, and debounced server-side body search.

#### Scenario: Operator browses and filters a large knowledge base
- **WHEN** the user switches to `Most used`, applies `Standing rules`, or searches inside a topic or entry body
- **THEN** the list updates with clean metadata badges, humanized topics, and matching entries

### Requirement: Mobile Knowledge closes the candidate write-up and HQ revision loop

The mobile Knowledge sheet SHALL let users expand pending captured notes (`candidate_items`) to prefill an HQ write-up request, toggle between original and translated text in the entry reader when both halves exist, and invoke `Ask HQ to revise` from the entry reader to prefill HQ chat with the entry ID.

#### Scenario: Operator asks HQ to write up pending notes or revise an entry
- **WHEN** the user taps a pending notes action or selects `Ask HQ to revise` on an entry
- **THEN** the sheet closes and prefills the HQ composer with a targeted prompt referencing the candidate or entry ID

### Requirement: Bare unique-slug wikilinks resolve cleanly and expose live backlinks
The knowledge engine SHALL resolve bare `[[slug]]` references when exactly one live entry carries that slug, while preserving exact `[[topic/slug]]` and superseded-chain resolution and flagging duplicate slugs as `ambiguous-link`. Index rows SHALL include `backlink_count` and a non-sensitive plaintext `snippet`; entry details SHALL include live `backlinks`.

#### Scenario: Unique bare-slug wikilink resolves and generates a backlink
- **WHEN** live entry `workflows/cleanup` contains `[[alias-guard]]` and exactly one live entry `pitfalls/alias-guard` has slug `alias-guard`
- **THEN** `lint` does not report `[[alias-guard]]` as `broken-link`
- **AND** `GET /api/hq/knowledge` reports `backlink_count: 1` on `pitfalls/alias-guard`
- **AND** `GET /api/hq/knowledge/entry?id=pitfalls/alias-guard` returns `workflows/cleanup` in `backlinks`

#### Scenario: Ambiguous bare-slug wikilink is not guessed
- **WHEN** two live entries `pitfalls/retry` and `workflows/retry` share slug `retry` and another entry references `[[retry]]`
- **THEN** `lint` reports `ambiguous-link` and does not attach a guessed backlink

#### Scenario: Sensitive entry never leaks plaintext in index snippet
- **WHEN** a sensitive or encrypted entry is returned by `GET /api/hq/knowledge`
- **THEN** its `snippet` field is empty and the private key is not touched

### Requirement: Sensitive knowledge entries support masked-by-default reads via explicit reveal
`GET /api/hq/knowledge/entry` SHALL accept an optional `reveal` parameter (`0` or `1`). Passing `reveal=0` for a sensitive or encrypted entry SHALL skip private-key decryption and return empty `body`/`alt_body` while preserving `sensitive`/`encrypted` markers. Omitting `reveal` or passing `reveal=1` SHALL decrypt on demand. GUI readers SHALL mask sensitive entries until explicitly revealed.

#### Scenario: Masked sensitive read with reveal=0 skips decryption
- **WHEN** an owner requests `GET /api/hq/knowledge/entry?id=accounts/prod-key&reveal=0` for an encrypted entry
- **THEN** the server responds `200` with `sensitive: true`, `encrypted: true`, and empty `body` without reading the vault private key

#### Scenario: Explicit reveal=1 decrypts sensitive entry for the owner
- **WHEN** an owner requests `GET /api/hq/knowledge/entry?id=accounts/prod-key&reveal=1` with a reachable vault key
- **THEN** the server responds `200` with the decrypted `body`

### Requirement: Owner health endpoint exposes carrier sync, rule budgets, lint suggestions, and vault custody
`gtmux serve` SHALL expose an owner-only `GET /api/hq/knowledge/health` endpoint (`403` for guests) returning local agent carrier sync states, `LOCAL.md` and `machine.md` byte sizes against the 24 KiB budget, `lint` finding counts with top `escalation_due` recurring entries, and sensitive vault custody status.

#### Scenario: Owner reads knowledge health summary
- **WHEN** an owner requests `GET /api/hq/knowledge/health`
- **THEN** the response is `200` JSON containing `carriers`, `budgets`, `lint`, and `vault` summaries without leaking any sensitive entry bodies or private keys

#### Scenario: Guest is refused knowledge health
- **WHEN** a guest token requests `GET /api/hq/knowledge/health`
- **THEN** the server responds `403`

### Requirement: Web provides a standalone calm main-workspace Knowledge Base view with remote governance
The Web client SHALL provide a standalone main-workspace Knowledge Base view reachable from top-level navigation and `⌘K` even with no running HQ pane. It SHALL use localized plain labels, a calm 3-pane desktop layout with focus-preserving live search, clickable `[[wikilinks]]`, backlinks, masked Vault reveal, an `ⓘ` info inspector, and wired remote owner actions.

#### Scenario: Standalone Web Knowledge view opens without a running HQ pane and preserves search focus
- **WHEN** an owner opens the standalone Knowledge view with zero running HQ panes and types into the live search box
- **THEN** the view loads from `/api/hq/knowledge`, keeps keyboard focus inside the search input across result updates, and renders localized topic/status labels

#### Scenario: Web owner completes a pending promotion action from the reader
- **WHEN** an owner clicks `Write instructions` (`carry`) or `Archive` (`retire`) on a knowledge entry in Web
- **THEN** the client posts the matching action to `POST /api/hq/knowledge/act` with revision/reason validation and refreshes the entry and index

### Requirement: macOS Knowledge reader supports selectable prose, clickable wikilinks, masked vault reveal, and grouped HQ background checks
The macOS Knowledge workspace SHALL present a calm 3-pane layout (`All`, `Inbox`, `Active Rules`, `Vault`, `Topics`) with search/filter/sort, a `Manage` popover for backup and health, a prominent entry title, selectable `MarkdownBody` prose, clickable `[[wikilinks]]`, standard link/italic rendering, and masked-by-default sensitive entries. `HQWorkspaceConversation` SHALL group consecutive `turn.signal == true` turns into one disclosure row.

#### Scenario: Consecutive HQ background wake turns group into one disclosure row
- **WHEN** HQ conversation history contains 4 consecutive turns with `signal == true`
- **THEN** `HQWorkspaceConversation` renders one grouped disclosure row showing the count `4` instead of 4 identical stacked rows

#### Scenario: Sensitive entry on macOS remains masked until explicit Reveal
- **WHEN** a user selects a sensitive knowledge entry in macOS `HQKnowledgeView`
- **THEN** the reader loads without `--reveal`, shows a locked placeholder with a Reveal button, and only decrypts when the user clicks Reveal

### Requirement: Mobile Knowledge streamlines reading hierarchy, supports Active Rules and Vault views, and refines iPad split
The Mobile Knowledge interface SHALL provide `All`, `Inbox`, `Active Rules`, and `Vault` views, display `tags` and `backlinks`, mask sensitive entries until explicitly revealed (`reveal=0` → `reveal=1`), move `Record details` into an `ⓘ` info sheet, support pull-to-refresh and retry, match primary CTA icons to each action, auto-dismiss completion notices, and split iPad layouts at `>= 680pt` with an `HQCard` entry.

#### Scenario: Mobile reader masks sensitive entry until tapped Reveal and opens Entry Info on demand
- **WHEN** a user opens a sensitive entry on Mobile
- **THEN** the initial fetch passes `reveal=0`, displays a locked prompt until `Reveal` is tapped, and keeps record metadata inside the `ⓘ` Entry Info sheet rather than inline under the prose

### Requirement: Owner-authenticated remote knowledge capture
The server SHALL expose `POST /api/hq/knowledge/capture` restricted to owners (`403` for guests) that validates the target topic and lesson text and appends a pending candidate via the flock-serialized spool.

#### Scenario: Owner captures a note while guests are refused
- **WHEN** a guest posts to `/api/hq/knowledge/capture` and then an owner posts `{topic: "pitfalls", lesson: "Use /bin/rm in scripts"}`
- **THEN** the guest receives `403`, the owner receives `200` with the created candidate key, and the candidate appears in `GET /api/hq/knowledge`.

### Requirement: Extended remote knowledge governance actions
`POST /api/hq/knowledge/act` SHALL remain owner-only and support `promote` (with `audience`, optional `repo`, `why`, and optional 1-step `carry_now`), `dismiss` (settling a pending candidate with reason), `confirm` (confirming a hypothesis entry), and `sync` (synchronizing local machine rule carriers), while preserving sensitive-entry boundaries.

#### Scenario: One-step promote with carry_now writes the rule immediately
- **WHEN** an owner posts `op: "promote"` with `audience: "hq"`, `why`, and `carry_now: true` for a live unpromoted entry
- **THEN** the entry is promoted and carried into `LOCAL.md` in one request, returning `200` with the applied reference, while attempting `audience: "machine"` on a sensitive entry is refused with `400`.

### Requirement: Cross-surface governance controls on Web, macOS, and Mobile
Web, macOS, and Mobile knowledge views SHALL expose calm, user-facing controls for quick capture (`+ Capture`), 1-step rule promotion (`Promote to rule`), candidate dismissal (`Dismiss`), hypothesis confirmation (`Confirm`), and local agent carrier sync (`Sync local agents`).

#### Scenario: User captures, dismisses, promotes, confirms, and syncs across surfaces
- **WHEN** a user uses the capture form, candidate dismiss action, promote-to-rule control, hypothesis confirm control, or sync button in Web, macOS, or Mobile
- **THEN** the corresponding backend verb or CLI command executes with validated parameters and the UI refreshes cleanly without leaving stale state.

### Requirement: Owner-only CAS revision endpoint and encrypted sensitive revisions
The knowledge engine and HTTP server MUST allow an authenticated owner to revise a live entry in place via `POST /api/hq/knowledge/revise` (and `gtmux knowledge revise` from HQ home) using `base_revision` optimistic concurrency control through `ApplyReview`. A stale `base_revision` MUST fail with `409 Conflict` without modifying the ledger, guests MUST receive `403`, and revising a sensitive entry MUST encrypt the revised body at rest before appending to the ledger.

#### Scenario: Concurrent edit returns 409 Conflict and sensitive edits stay encrypted
- **WHEN** an owner submits `POST /api/hq/knowledge/revise` with the current `base_revision`
- **THEN** the ledger appends a `supersede` record via `ApplyReview` and returns the new revision receipt
- **AND WHEN** a second edit submits the stale `base_revision`
- **THEN** the server rejects it with HTTP `409 Conflict`
- **AND WHEN** a sensitive entry is revised
- **THEN** the appended ledger line stores encrypted ciphertext (`body_enc`) and never plaintext `body`

### Requirement: Owner-only read-only revision history across surfaces
The knowledge engine and HTTP server MUST expose read-only revision history via `GET /api/hq/knowledge/history?id=<id>&reveal=0|1` (and `gtmux knowledge history <id> --json`) returning newest-first revision metadata along the entry's `add`/`supersede` chain while keeping encrypted historical bodies masked unless `reveal=1` is requested.

#### Scenario: History lists prior revisions and masks encrypted records by default
- **WHEN** an owner requests `GET /api/hq/knowledge/history?id=<id>` after revising an entry
- **THEN** the response lists both the current and prior revisions in reverse chronological order with timestamps and revision reasons
- **AND WHEN** the entry is sensitive and `reveal=1` is not set
- **THEN** historical `body` fields remain empty

### Requirement: Calm in-place Markdown editing and history across Web, macOS, and Mobile
Web (`#kb-workspace`), macOS (`HQKnowledgeView`), and Mobile (`KnowledgeEntryReader` / `KnowledgeSheet`) MUST offer an opt-in in-place Markdown editor with Write/Preview switching, CAS `base_revision` submission, conflict preservation of unsaved drafts, sensitive-entry reveal gating before edit, and a read-only Revision History section inside Entry Info.

#### Scenario: User edits an entry in place and views revision history
- **WHEN** an owner opens an unmasked entry and chooses `Edit`
- **THEN** the surface displays Title, Body (with Write/Preview), and reason fields and submits `base_revision` on Save
- **AND WHEN** a sensitive entry is still masked
- **THEN** `Edit` is unavailable until the user explicitly reveals the entry
- **AND WHEN** the user opens Revision History in Entry Info
- **THEN** prior revisions appear read-only without mutating the ledger

### Requirement: Locked vault entries cannot be overwritten and secret HTTP reads are non-cacheable
When a sensitive encrypted entry cannot be decrypted on the host, `GET /api/hq/knowledge/entry?reveal=1` MUST set `vault_locked: true` with an empty `body` rather than returning editable placeholder text, clients MUST disable in-place editing while `vault_locked` is true, `ApplyReview` MUST refuse revising an encrypted entry when the vault identity is unavailable, and both `/api/hq/knowledge/entry` and `/api/hq/knowledge/history` MUST send `Cache-Control: no-store`.

#### Scenario: Locked vault prevents editing and encrypted carry is refused
- **WHEN** an owner requests an encrypted entry with `reveal=1` while the vault private key is unavailable
- **THEN** the response sets `vault_locked: true` with `body: ""` and `Cache-Control: no-store`
- **AND** Web and Mobile display a locked-vault notice and disable `Edit`
- **AND WHEN** a caller attempts to `carry` an encrypted entry into `LOCAL.md` or promote a `hypothesis` entry
- **THEN** the engine refuses with a clear error without writing an empty or unverified rule

### Requirement: Folded revision history, lineage privacy, and coherent caches
`KnowledgeHistory` MUST compute each revision's `revision` token from the folded entry state so the current row matches `entry.revision`, MUST mask historical bodies for any entry ever marked sensitive along its lineage (even after retirement), and `loadIndexCache` MUST guard against read-write races and invalidate on every ledger or candidate mutation.

#### Scenario: History revision matches entry.revision and retired sensitive history stays masked
- **WHEN** an entry is revised and queried via `KnowledgeHistory(id, false)`
- **THEN** the `current: true` row's `revision` equals `KnowledgeEntry(id).Revision`
- **AND WHEN** a plaintext entry is later marked sensitive and retired
- **THEN** `KnowledgeHistory(id, false)` returns `sensitive: true`, `current: false`, and empty `body`

### Requirement: Bilingual-safe editing and cross-surface governance parity
Web, macOS, and Mobile MUST toggle between the primary and alternate language halves accurately, edit whichever half the user selected without silently clobbering the other half, use the canonical `BuiltinTopics` vocabulary for Quick Capture, and preserve CAS `base_revision` snapshots and sensitive-entry masking across retries and post-action refreshes.

#### Scenario: Editing alternate language half preserves primary half and Web Sync / Mobile CAS work cleanly
- **WHEN** a user viewing the `alt` language half of a bilingual entry clicks `Edit` and saves
- **THEN** the client preserves the primary `title`/`body` and submits updated `alt_lang`/`alt_title`/`alt_body`
- **AND WHEN** the user clicks `Sync local agents` on Web
- **THEN** `POST /api/hq/knowledge/act` is invoked with `{op: "sync"}` and displays a confirmation notice

### Requirement: Cross-surface topic icons, tinted pills, and custom slug parity
macOS, Web, and Mobile/iPad knowledge views MUST assign each built-in topic and custom fallback a distinct icon and low-saturation tint outside DESIGN §9 status colors. Topic navigation and headers MUST prefix each topic with its icon, entry rows in mixed views MUST render an icon+label topic pill (hidden when filtered to a single topic), and macOS MUST humanize custom topic slugs identically to Web and Mobile.

#### Scenario: Topic pills show in mixed views and hide in single-topic views
- **WHEN** an operator browses All knowledge, Standing rules, Inbox, Vault, or Search on macOS, Web, or Mobile/iPad
- **THEN** topic navigation/headers display each topic's icon, entry rows show a compact icon+label topic pill, and `agent-reliability` displays as `Agent reliability` across all three surfaces
- **AND WHEN** the operator filters the list to a single specific topic
- **THEN** the redundant per-row topic pill is hidden

### Requirement: Standing rules naming and top explanation banner across surfaces
macOS, Web, and Mobile/iPad knowledge views MUST label the rules filter "Standing rules" (EN) / "常驻规则" (ZH) and display a concise top explanation banner when selected, clarifying that standing rules are promoted into HQ or local agent instruction files while all other knowledge stays in the library for HQ to look up on demand.

#### Scenario: Standing rules view explains promoted rules versus on-demand entries
- **WHEN** an operator selects `Standing rules` / `常驻规则` on macOS, Web, or Mobile/iPad
- **THEN** a top explanation banner clarifies that standing rules load automatically in new sessions while other knowledge stays in the library for on-demand lookup

### Requirement: Structured human-friendly knowledge reading preserves exact source slices

Across macOS, Web, and Mobile/iPad, reading a knowledge entry SHALL surface explicit takeaway paragraphs in a top Takeaways card when surrounded by longer prose, and fold trailing evidence or history sections into a collapsed disclosure with a count hint. Splitting SHALL use exact source substrings with zero character loss and SHALL leave bodies intact when reference links or HTML comments are present.

#### Scenario: Buried rule and trailing provenance fold cleanly without losing text

- **WHEN** an entry contains incident prose, an explicit `通用判据：` or `Rule:` paragraph, and trailing `2026-10-10 新增…` / `出处：…` lines
- **THEN** the explicit rule appears in the top Takeaways card, the trailing dated/provenance lines fold into the collapsed Evidence & history disclosure, and no characters are dropped or rewritten

#### Scenario: Code fences, reference links, and HTML comments stay safe

- **WHEN** a history-like heading sits inside a fenced code block, or the body contains `[ref]:` definitions or `<!--` comments
- **THEN** fenced headings do not trigger folding, and reference-link or comment-bearing bodies remain unsplit in a single Markdown scope

### Requirement: Standing-rule promotion uses three scope cards, optional notes, and separate product feedback

Across macOS, Web, and Mobile/iPad, standing-rule promotion SHALL show three scope cards (`hq`, `machine`, `repo`, or `hq` only for sensitive entries), apply non-sensitive rules in one step, and place product feedback (`everyone`) in secondary actions. Notes on promote, feedback, retire, withdraw, and dismiss SHALL be optional in the UI while sending a non-empty default audit reason to the CLI/API when blank.

#### Scenario: Applying a standing rule requires no forced typing

- **WHEN** a user opens Promote to rule on a non-sensitive entry and leaves the optional note empty
- **THEN** the three scope cards (`hq`, `machine`, `repo`) exclude product feedback, the primary Apply rule button is immediately enabled, and submitting sends a non-empty default audit reason with immediate rule write

#### Scenario: Product feedback stays separate and optional

- **WHEN** a user invokes Send feedback to gtmux from an entry's secondary actions on a non-sensitive entry
- **THEN** it prepares a product feedback (`everyone`) promotion without auto-carrying into local rule files, using an optional note with a default audit reason

### Requirement: macOS surfaces governance actions and readable list previews alongside playbook authoring rules

On macOS, entry toolbars SHALL expose Retire, Ask HQ to refine, and Send feedback to gtmux outside the collapsed Info inspector, and list rows SHALL show a single-line preview while masking sensitive entries. The shipped HQ playbook (`en` and `zh`) SHALL instruct HQ to author entries as top concise rule bullets plus `## Evidence & history` / `## 证据与历史` and flag obsolete pitfalls for retirement.

#### Scenario: macOS list rows mask sensitive previews and expose governance actions

- **WHEN** the macOS knowledge view renders ordinary and sensitive entries
- **THEN** ordinary rows show a single-line takeaway/prose snippet, sensitive rows show only an encrypted placeholder without body text, and the detail toolbar exposes Retire and Ask HQ to refine directly

### Requirement: Knowledge supports first-class user preference entries and HQ decision-time consultation
The knowledge ledger SHALL support `preference` as a first-class entry kind (`KindPreference`) alongside `facts`, `howto`, `pitfalls`, `judgment`, and `decisions`. `gtmux knowledge consult` SHALL support HQ decision-time actions (`communicate`, `prioritize`, `propose`, `escalate`) and SHALL allow `role: "hq"` to consult `preference` entries while keeping unscoped preference entries out of generic worker dispatch echo.

#### Scenario: HQ consults user communication preferences before reporting
- **WHEN** a `preference` entry is recorded for HQ and `Consult` runs with `role: "hq"` and `action: "communicate"`
- **THEN** the matching preference card is returned within the token budget
- **AND** a generic `role: "worker"` consult without explicit machine/repo scope does not receive unscoped HQ preference entries

### Requirement: Transcript mining captures standing positive preferences and per-project human focus
The transcript miner SHALL emit `approval` candidates for explicit standing preference statements following an assistant reply, and SHALL track per-project human activity counts in its incremental ledger while remaining a leaf package with no dependency on `internal/knowledge`.

#### Scenario: Standing positive preference is mined while generic praise is ignored
- **WHEN** a human replies after an assistant turn with an explicit standing preference such as `"以后都按这个风格写"` or `"I prefer concise bullet summaries from now on"`
- **THEN** `mine.Run` emits a `Candidate` with `Kind == "approval"` and `spoolFromMined` maps it to topic `"best-practices"` with key `"best-practices/pref-mined-<id>"`
- **AND** generic acknowledgments such as `"ok"`, `"好的"`, `"thanks"`, or `"可以"` emit no `approval` candidate

#### Scenario: Mixed correction and preference lines keep correction precedence
- **WHEN** a human reply matches both correction cues and approval cues (for example `"不对，以后都先跑测试"`)
- **THEN** `mine.Run` classifies the candidate as `Kind == "correction"` rather than `Kind == "approval"`

#### Scenario: Per-project focus is tallied and pruned by TTL
- **WHEN** human turns are processed across multiple projects and `mine.ReadStatus` is queried
- **THEN** `Status.TopProjects` reports each project's human line count, distinct session count, and latest activity timestamp sorted by activity descending, and projects inactive beyond the 90-day signature TTL are pruned on save

### Requirement: Dream planning detects overlapping and stale preference drift
`knowledge.PlanDream` SHALL flag live non-sensitive `preference` entries that overlap within the same repository scope or remain stale and unreinforced beyond 90 days for temporal-supersession review.

#### Scenario: Overlapping preferences in the same scope are flagged for temporal reconciliation
- **WHEN** two live non-sensitive `preference` entries share the same `AudienceRepo` scope and share a normalized tag or overlapping significant title tokens
- **THEN** `dreamPlan` includes preference-drift review reasons on the overlapping entries, prioritizes reconciling them, and appends a temporal-supersession instruction to the packet

#### Scenario: Stale unreinforced preference is flagged without flagging recently used preferences
- **WHEN** a live non-sensitive `preference` entry has `Hits == 0` and has been inactive for more than 90 days
- **THEN** `dreamPlan` flags it as a stale unreinforced preference for review
- **AND** a `preference` entry with recent activity or non-zero hits is not flagged as stale
