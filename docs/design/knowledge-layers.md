# Three axes and four readers of knowledge: kind · provenance · audience

The chief of staff carries three "places where rules and facts get written down", and they all look like knowledge but belong to completely different owners.
Blur them and you get this illusion: a general improvement that everyone should have received stays in one machine's private ledger
(on 2026-09-05 the commander asked exactly that: 「我以为知识库是个性化的本地用户信息，这个看起来是通用的优化建议」, "I thought the knowledge base was personal local user info; this looks like a general optimization suggestion").

This document answers four questions: where knowledge lives, what one entry is, where it came from, and who must know it.
The same ground for a READER rather than a maintainer is [docs/knowledge.md](../knowledge.md).
The first is the "three layers"; the other three are the "three axes" every entry carries (openspec change `hq-knowledge-engine`;
the research behind it is in `knowledge-engineering-research.md`).

## What "the knowledge base" is, and what it is not

The knowledge base is one folder, `~/.config/gtmux/hq/knowledge/` (the commander asked for this
pinned down on 2026-09-14: 「这里的知识库具体指什么」). It holds:

- the ledger, `.ledger.jsonl`: append-only, written only through `gtmux knowledge add /
  supersede / retire / promote / land / …`, every change in the audit stream;
- the topic files gtmux renders from it (`pitfalls.md`, `best-practices.md`, `accounts.md`, …),
  overwritten on every render, never hand-edited;
- `promotions/`, the take-away briefs of entries promoted and not yet landed;
- `tools/`, HQ's scripts, each named by one `howto` entry (kb-tools-in-knowledge).

`~/.config/gtmux/knowledge/machine.md` is NOT part of it, and the two folders being one
letter apart is the reason this paragraph exists (asked twice, 2026-09-18). That file is
the OUTBOX: the entries whose audience is `machine`, rendered for distribution. Naming them
store and outbox is what failed to land, twice, with the person who asked: the difference
that explains itself is the READER. HQ's ledger is not automatically loaded into every
worker's context. Distribution puts an index in each supported agent's instruction file,
pointing to this generated master. This is a context-loading convention, not a filesystem
access boundary between agents running as the same user. The store
is written by the verbs and read by HQ; the outbox is generated, and deleting it costs
nothing because the next `sync` writes it again. The main authored records and generated views:

```
~/.config/gtmux/
├── hq/                        HQ's home — everything below is its records (档案)
│   ├── AGENTS.md              the charter, gtmux-owned, regenerated on update
│   ├── CLAUDE.md              imports AGENTS.md for Claude Code
│   ├── LOCAL.md               the operator's rules, seeded once, never overwritten
│   ├── workspace/             CLI-managed matters, instructions and receipts; not knowledge
│   ├── notes/board.md         HQ's current posture, not knowledge
│   └── knowledge/             THE KNOWLEDGE BASE
│       ├── .ledger.jsonl      the authority: append-only, every change
│       ├── <topic>.md         rendered from the ledger, never hand-edited
│       ├── promotions/        briefs for entries promoted, not yet landed
│       └── tools/             HQ's scripts, each named by one entry
└── knowledge/machine.md       GENERATED: the `machine`-audience entries, for every agent
```

An entry is one lesson with a kind, a provenance count, a lifecycle and, once promoted, an
audience. HQ can look it up on demand. At dispatch, `gtmux spawn` prints up to four
matching entries to its caller; HQ decides what to pass to the worker. Promoted entries
also reach their audience through the instruction files described below.

`LOCAL.md` (the commander's standing rules, in context every turn), `AGENTS.md` (gtmux's
charter) and `notes/board.md` (HQ's current posture) are outside it. The home folder,
including these records and the knowledge base, holds **HQ's records** (档案): what `gtmux hq --export` packs,
`--import` restores and `--records` measures. The bundle was called "memory" until
2026-09-14; the word was retired because it read as a name for the knowledge base and
collides with what "memory" means for an agent's context.

## Three layers: where knowledge lives

| | Factory charter `AGENTS.md` | Your rules `LOCAL.md` | This machine's ledger `knowledge/` |
|---|---|---|---|
| Owner | the gtmux product | this operator | this machine's chief of staff |
| Who writes it | code: `hqInstructions` in `internal/hq/hq.go` + `playbook_zh.go` | you, by hand; `knowledge land` for audience `hq` appends a marked section | the chief of staff, as it works |
| How it updates | change the code + bump `hqPlaybookVersion` → shipped with `gtmux update`, regenerated | you edit it; **gtmux never overwrites it** (seeded once) | `gtmux knowledge add/supersede/retire/…`, an append-only ledger |
| When it applies | in context every session | in context every session (the `@LOCAL.md` import at the end of `AGENTS.md`) | on demand: spawn prints matches for the repo and goal to its caller; HQ chooses what to relay, or looks entries up itself |
| Shape | one managed document, not hand-editable | one document of yours | a ledger with provenance (`internal/knowledge`; supersede, retire, audited) |

**A `[[link]]` follows the entry that replaced its target.** `supersede` gives the rewritten
lesson a new id. Before link resolution was added, a body naming the old id could fail to
reach the live entry without an explicit error. The original investigation recorded
38 of 524 entries on the design machine carrying such a link, and one lesson referenced by six entries
and reachable from none of them until somebody noticed it was missing from the base. The
successor was never lost — every supersede records it and the linter has been computing it
all along in order to SAY the link was stale. Reporting it is not the same as using it, so
the fold now resolves each link to the entry that is actually there, following a chain to
its end. A name nothing replaced is left as written; if it names no live target, lint reports
`broken-link`, even if the author intended a placeholder for a future entry.

The import order is deliberate: the body of `AGENTS.md` comes first and `@LOCAL.md` last, so your rules extend and override the factory charter.

Scripts are ledger entries with a file attached (kb-tools-in-knowledge, 2026-09-14). A script HQ
writes lives in `knowledge/tools/`, and one `howto` entry names its path and says when to run it;
the ledger is the only index of what HQ can do. On the design machine a top-level `tools/` had
grown its own `README.md` index while the ledger pointed at the same scripts thirty times, so one
question had two indexes, and the README was the one nobody read before dispatching. `gtmux knowledge lint`
reports a script no entry names (`orphan-tool`) and an entry naming a script that is not there
(`broken-tool`). These are the main authored records, not an exhaustive file listing:
for example, the home also has the generated `CLAUDE.md` importer. A design brief belongs
in `notes/`, rather than a separate `designs/` index.

## Three axes: the three slots on every entry

Every ledger entry occupies one slot on each of three orthogonal axes. Both the chief of staff and a human can answer "what is this, where did it come from, who is it for".

**Kind: what it is.** One level finer than CoALA's semantic / procedural memory split:

| kind | Meaning | Example |
|---|---|---|
| `facts` | how this machine, this account, this world is | the office network TLS-resets wrangler |
| `howto` | how something is done | release: push the tag, wait for the app job, install |
| `pitfalls` | don't do this | don't target a udid when installing; it hangs on a locked phone |
| `judgment` | how to judge in which situation | the context window ceiling is what it actually reached, not the model name |
| `decisions` | why A was chosen over B | distribution carries only an index, not full text, because the block enters every session's context |

`topic` remains the id prefix and a free tag (`--tags`); the topics the chief of staff declares itself are unchanged. Entries written before the axes existed
get a kind mapped from a fixed table at read time and are marked "presumed" (rendered with a `?`); `gtmux knowledge kind <id> <kind>` confirms it;
the ledger file itself is never rewritten, and the first write in the new format backs the old file up as `.ledger.jsonl.bak-v1`.

**Provenance: where it came from, and how many times.** `correction` (the commander corrected it) · `recurrence` (the same trap hit again) ·
`mined` (dug out by session mining) · `capture` (a worker jotted it down) · `self` (the chief of staff observed it), with a count.
`gtmux knowledge hit <id>` raises the count; the miner records one automatically when it recognizes an error signature already in the ledger. A lesson already
in the ledger whose count keeps rising is a reason to review the lesson and its delivery;
the count alone does not establish whether anyone read it. This is a recurrence count,
not ACE's separate helpful/harmful feedback counters ([ACE §3.1](https://arxiv.org/html/2510.04618v1#S3.SS1)).
`corrections` used to be a topic, which classified by "who told me"; now it is this slot.

**Audience: who must know it.** This axis is filled only at promotion, four words, the same four shown on both screens:

| `--for` | Word | Who reads it | Where it lands |
|---|---|---|---|
| `hq` | HQ | only the chief of staff itself | `LOCAL.md`, gtmux appends a section |
| `machine` | this machine | every agent on this machine | one master copy at `~/.config/gtmux/knowledge/machine.md`, plus an index block in each agent's global instruction file |
| `repo:<path>` | repo | agents working in that repo | a block in that repo's `AGENTS.md` (`CLAUDE.md` when that is all there is), not committed |
| `everyone` | everyone | all gtmux users | the gtmux product: a pre-filled GitHub issue |

If "who" cannot be determined, it should not be promoted; it stays in the ledger.

There is also a `hypothesis` state: a lead from mining or self-report not yet confirmed; `add --hypothesis` puts it in its own section,
undistributed, and `confirm <id>` makes it regular.

## Two languages: one entry, both halves

Every entry records the language it was written in (`lang`) and may carry the other as an
alternate half (title and body), written by HQ for that language's reader; gtmux never
translates, since it calls no model. Readers get their language by one rule on every
surface: the source when it matches, else the alternate, else the source with a tag saying
which language it is. Files on this machine (topic files, `machine.md`, the agents' index
blocks, repo blocks) render in the base's majority language; the syncing process's own
language is ignored, because launchd leaves `GTMUX_LANG` unset and a block that flipped per
renderer would churn every agent's file. The `everyone` brief and its issue prefill go out
in English. A missing half is a `monolingual` lint count HQ works down in batches; it never
blocks a capture. Change `kb-bilingual`, 2026-09-14.

## Sensitive entries: the commander's own detail

The base may hold the commander's own detail: an account, a personal fact, a credential they
chose to keep here (2026-09-14: 「KB 可以记录敏感信息，但是要求用户确认好」). Two rules make it
safe enough on a machine that is theirs. **Ask first, and record the asking**: HQ shows the
exact title and body, gets an explicit yes in that turn, and writes with `--sensitive
--confirmed "<their words>"` (or marks an existing entry with `sensitive <id> --confirmed …`);
the ledger refuses a sensitive write with no words, but cannot verify who actually agreed.
**It stays out of distribution**: `promote` accepts only
`hq` for it, `machine.md` and the repo blocks never render it, and every surface shows a lock.
`lint` reports `unmarked-sensitive` for an entry that reads like a credential without the
mark; this calls for review, and does not prove whether consent was obtained. Other people's secrets are still out of scope:
the ledger may hold a pointer to where they live, never the secret itself. Sensitive entries'
bodies (`Body` and `Alt.Body`) are encrypted at rest in `.ledger.jsonl` with cgo-free `age`
X25519 (`body_enc`), redacted in `0600` rendered topic `.md` files, and custody of the vault
key is handled by OS adapters (macOS Keychain, Linux Secret Service, or a `0600` key file
fallback, overridable via `GTMUX_KB_KEY`). Export normally requires a passphrase
(hq-export-passphrase); the explicit `--plain` option writes an unencrypted archive instead.

## The exit: promote → land, or withdraw

The ledger is private to the machine, but it grows entries bigger than the machine. The exit is a fixed sequence of commands, so nobody has to remember to do it:

1. The chief of staff judges an entry big enough → `gtmux knowledge promote <id> --why … --for <hq|machine|repo:<path>|everyone>`
2. gtmux writes a take-away brief under `knowledge/promotions/`: the lesson verbatim, why, the audience, full provenance, and the exit for that audience
3. Land it. For the first three audiences gtmux moves it for you: `gtmux knowledge land <id>` writes it where that audience reads and closes it.
   `everyone` is a human opening an issue (the brief has a pre-filled link; on both screens it is "Feedback to gtmux ↗"), then `land <id> --ref <issue link>`.
   Moving it yourself is fine too: `land <id> --ref <where>`
4. The chief of staff judged wrong and the entry is not worth moving: `gtmux knowledge withdraw <id> --why …`, and the entry returns to "alive".
   `retire` would be wrong here (the entry is not wrong), and so would an invented provenance
5. `gtmux doctor` watches the queue: anything unmoved for about two weeks is flagged; `everyone` is not counted as overdue, since the product's business should not put a red line on the user

## Distribution: how machine knowledge reaches every agent

The `machine` master copy is rendered by gtmux, which then maintains a managed block, with sentinels and a hash, in every supported agent's global instruction file:
Claude Code `~/.claude/CLAUDE.md`, Codex `$CODEX_HOME/AGENTS.md`, opencode `~/.config/opencode/AGENTS.md`,
Kimi Code `$KIMI_CODE_HOME/AGENTS.md`, DeepSeek Harness `$DSH_HOME/AGENTS.md`, Antigravity CLI `$AGY_CONFIG_DIR/GEMINI.md` (paths recorded in the agent registry `internal/agents`).

The block carries each entry's kind, title, ID and up to 120 runes of its first body line,
plus the master path. It does not copy whole bodies, but its total size still grows with
the number of distributed entries; there is no overall size cap. Agents can read the
master for details. Content outside the block is never touched; a block edited by hand makes `sync` refuse to overwrite,
and only `--force` writes. `gtmux knowledge sync` refreshes, `carriers` shows each agent's state, doctor has a "knowledge distribution" row, and `--fix` fills in what is missing or stale.

The `repo` block carries the full text (small; only that repo's agents read it); gtmux writes the file without committing, the commit is yours.

## Beyond the three layers: the candidate pool and two gates

`gtmux capture "<one lesson> @<topic>"` is the cheapest entry point: a worker jots one line, which lands in the candidate pool at
`knowledge/.pending-distill.jsonl`, and the ledger is untouched. The pool's second feeder is the session miner
(`gtmux knowledge mine`, which serve runs once a day): no model involved. It filters
recognized harness/wake text, recorded send heads and long pastes from session logs,
then looks for correction-shaped user turns after replies and recurring shell errors.
These are candidates for review; the filters cannot prove every remaining turn was human-authored.

The chief of staff's distill is the **only quality gate**: merge candidates about the same thing into one entry (`knowledge add --capture k1,k2,…`;
`capture --list` already groups them by family), or reject with a reason (`dismiss --why …`; a rejection leaves a trace too). Distill changes ledger entries incrementally,
and `supersede` keeps the old text (`show <old id>` still reads it). The renderer then
regenerates topic files from the ledger. This separates curation from rendering; it is
not an LLM rewriting all prior knowledge. [ACE §2.2–3.1](https://arxiv.org/html/2510.04618v1#S2.SS2)
describes brevity bias and context collapse under repeated LLM rewriting, and proposes incremental updates.

The second gate audits the ledger itself: `gtmux knowledge lint` reports orphans, broken and stale links, likely duplicates, overdue promotions, unconfirmed kinds, and `ai-voice`: an entry that reads like a machine wrote it. That last one holds the mechanical half of the 2026-09-16 pass that rewrote 485 of 505 entries into plain language, and it borrows the humanizer skill's ranking, which is the whole of its design: chat residue, a decorative `⇒` and the in-house coinages are things this base has already decided against, so one sighting is a defect, while a dash, a bold run and a "not X, but Y" each have honest uses and count only in company. It reads prose only, never code, tables or quoted spans, and it never judges whether a contrast is earned — that reading stays with whoever rewrites the entry. It reports, never edits;
its one-line summary rides the self-check knock to the chief of staff. `neighbours` finds the closest entries, and `add` lists three before writing:
an entry about the same thing is a `supersede` of the existing one.

## Authoritative files

- The ledger with all its verbs, rendering, distribution, lint: `internal/knowledge/` (a leaf package; `hq` keeps only supervision)
- The miner: `internal/mine/`
- Design decisions and the rejected alternatives: `openspec/changes/archive/2026-09-12-hq-knowledge-engine/design.md` (D1 to D10)
- Research: `knowledge-engineering-research.md`

## Source reliability (first batch)

The candidate archive retains originals. Pending work is a view derived from accepted/
dismissed IDs in the ledger, rather than truncation of the archive. Selection and commit
share a process lock; a failed write preserves the prior ledger and pending work, while
a post-commit render failure reports how to repair views. Detail and `knowledge receipts`
expose sources; distribution still uses curated knowledge alone.

## Reader presentation

Mac and mobile use reader-facing names from their feature presentation modules. The default is HQ reference, distinct from standing HQ instructions. The recorded audience and pending/application state are always visible, while raw identifiers and destinations are disclosed on request. See [the reader guide](../knowledge.md#read-and-use-knowledge-in-the-interface). Display vocabulary never changes wire keys, permissions, machine rendering or the carry protocol. A recorded application does not prove that a running agent loaded content or that an issue shipped.
