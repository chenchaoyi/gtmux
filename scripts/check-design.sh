#!/usr/bin/env bash
# Design + architecture conformance check (run in CI).
#
# This is the automated half of the "did we actually follow the design?" /
# "is the architecture still sound?" review (see docs/test/TEST-PLAN.md). It can't
# judge visuals — that's manual acceptance against docs/design/mockup/ — but it
# guards the machine-checkable invariants so they can't silently drift.
set -euo pipefail
cd "$(dirname "$0")/.."

# Documentation-only CI checks the same source invariants without compiling the
# CLI or resolving transitive imports. Those remain gates in selected Go jobs.
source_only=false
case "${1:-}" in
  '') ;;
  --source-only) source_only=true; shift ;;
  *) echo "Usage: $0 [--source-only]" >&2; exit 2 ;;
esac
if [ "$#" -ne 0 ]; then echo "Usage: $0 [--source-only]" >&2; exit 2; fi
if $source_only; then echo "design-check: source-only; CLI build and transitive imports deferred to Go jobs"; fi

python3 scripts/test_design.py || exit 1

DESIGN=docs/design/DESIGN.md
THEME=macapp/Sources/GtmuxBar/Theme.swift
fail=0
note() { echo "design-check: $*"; }

# App and browser identity/document/reading/trace artifacts must not drift.
# Scripts that only use Node builtins always run; TypeScript-backed generators run when mobileapp/node_modules is present (and unconditionally in CI's mobile job).
if node mobileapp/scripts/gen-participant-web.cjs --check; then :; else fail=1; fi
if node mobileapp/scripts/gen-prompt-identity-web.cjs --check; then :; else fail=1; fi
if node mobileapp/scripts/gen-document-style.cjs --check; then :; else fail=1; fi
if [ -d mobileapp/node_modules/typescript ]; then
  if node mobileapp/scripts/gen-code-format.cjs --check; then :; else fail=1; fi
  if node mobileapp/scripts/gen-reading-web.cjs --check; then :; else fail=1; fi
  if node mobileapp/scripts/gen-conversation-web.cjs --check; then :; else fail=1; fi
  if node mobileapp/scripts/gen-trace-web.cjs --check; then :; else fail=1; fi
fi

# Exact private identifiers belong in CI/local configuration, never in this
# public checker or its diagnostics. Do this before any build/spec helpers.
if python3 scripts/check_private_source.py; then :; else fail=1; fi
unset GTMUX_PRIVATE_TERMS GTMUX_PRIVATE_TERMS_FILE GTMUX_PRIVATE_POLICY_REQUIRED

# 1. Status palette: the app's colors MUST equal DESIGN §9's authoritative hex.
for hex in EF4444 06B6D4 22C55E 8E8E93; do
  grep -qi "$hex" "$DESIGN" || { note "#$hex not in $DESIGN (spec changed?)"; fail=1; }
  grep -qi "$hex" "$THEME"  || { note "status color #$hex from DESIGN missing in $THEME"; fail=1; }
done

# 2. Architecture: the menu-bar app stays native — no systray regression.
if grep -rqi "systray" macapp/Sources 2>/dev/null; then
  note "macapp must stay native AppKit (no systray dependency)"; fail=1
fi

# 3. Architecture: the app stays a CONSUMER — it must not re-implement agent
#    detection; it only reads `gtmux agents --json` and shells `gtmux`.
if grep -rqi "list-panes\|gatherAgents\|classifyAgent" macapp/Sources 2>/dev/null; then
  note "macapp must consume 'gtmux agents --json', not re-detect agents"; fail=1
fi

# 4. The CLI must stay cgo-free (only the Swift app is native). Skipped where
#    there's no Go toolchain (the macOS CI job is Swift-only; Linux CI enforces it).
if ! $source_only && command -v go >/dev/null 2>&1; then
  if CGO_ENABLED=0 go build -o /dev/null ./cmd/gtmux 2>/dev/null; then :; else
    note "CLI failed to build cgo-free (CGO_ENABLED=0 ./cmd/gtmux)"; fail=1
  fi
fi

# 5. Spec validity: the OpenSpec capability specs must stay well-formed, so a
#    behaviour change can't land with a broken/missing spec. This is the automated
#    half of AGENTS.md's "spec ⇄ code ⇄ test consistency" rule (the spec-matches-code
#    and archive-hygiene halves are a review-gate checklist item). Needs node; both
#    CI runners (ubuntu + macOS) have it preinstalled, so a missing npx = a real gap.
# PINNED, not floating: 1.11.0 (2026-08-26) turned "the Purpose section is still the
# placeholder" into a WARNING, and --strict fails on warnings — so twelve specs written
# long before it went red on a repo nobody had touched. Same shape as the staticcheck
# break a week earlier: a gate that turns red on someone else's release schedule is not
# testing this repo. Raise this deliberately, with the spec cleanup it then demands.
#
# Its output goes to a log this run made for itself. A fixed /tmp/openspec-check.log was
# shared by every run on the machine: two at once overwrote each other, so a failing run
# printed the other run's "34 passed"; and where that file was not writable (another
# user's, a sandbox) the redirect itself failed, npx never ran, and the run reported
# FAILED over a stale log (2026-10-06). The wrapper checks npx's machine verdict
# and separates setup failures from invalid specs.
oslog="$(mktemp "${TMPDIR:-/tmp}/openspec-check.XXXXXX")"
trap 'rm -f "$oslog"' EXIT
if python3 scripts/openspec_check.py >"$oslog" 2>&1; then :; else
  cat "$oslog"; fail=1
fi

# 6. CLI command ↔ docs drift. Every user-facing command wired into the dispatch
#    (internal/app/app.go) MUST be listed in AGENTS.md's command registry — this is the
#    exhaustive reference, so a new/renamed command that isn't there is a drift (exactly
#    how `attach` once shipped undocumented). Internal/plumbing commands are exempt via
#    HIDDEN. The curated `gtmux --help` usage + docs/cli.md are a deliberate SUBSET, so
#    we can't require completeness there — instead we check them in REVERSE (a doc must
#    not reference a command that no longer exists). Spec↔behavior + "is this command
#    worth documenting in the curated usage/cli.md" stay REVIEW-GATE items (see below).
APP=internal/app/app.go
HIDDEN=" remote-link tunnel-client save-tab-order options app oneshot-run server-mode install-hooks uninstall-hooks uninstall-app "   # internal plumbing + back-compat aliases, not user commands
cmds=$(grep -oE 'case "[a-z][a-z0-9-]*"' "$APP" | sed 's/case "//;s/"$//' | sort -u)
# The command list is "Commands: `a`, `b`, … `uninstall`." — grab exactly that,
# truncating the prose that follows `uninstall` on the same line (else a command
# named in the description would falsely count as "listed").
listblock=$(awk '/Commands:/{f=1} f{print} /`uninstall`\./{exit}' AGENTS.md | sed -E 's/`uninstall`\..*/`uninstall`./')
for cmd in $cmds; do
  case "$HIDDEN" in *" $cmd "*) continue ;; esac
  needle=$(printf '`%s`' "$cmd")
  # Here-string, not `printf | grep -q`: grep -q closes the pipe on the first match,
  # SIGPIPE-ing printf ("write error: Broken pipe") — a timing-dependent flake that
  # failed CI at random. `<<<` feeds grep without a pipe, so there is nothing to break.
  grep -qF "$needle" <<<"$listblock" || {
    note "CLI command '$cmd' (dispatched in $APP) is NOT in the AGENTS.md command list — add it there (and weigh 'gtmux --help' usage + a docs/cli.md section)"; fail=1
  }
done
for clidoc in docs/cli.md docs/cli.zh.md; do
  for cmd in $(grep -oE '^## `gtmux [a-z][a-z0-9-]*`' "$clidoc" | sed -E 's/^## `gtmux ([a-z0-9-]+)`/\1/'); do
    grep -qxF "$cmd" <<<"$cmds" || {
      note "$clidoc documents 'gtmux $cmd' but it is not a dispatched command (renamed/removed → stale doc)"; fail=1
    }
  done
done

# 7. Check emitted wake vocabulary against both CLI docs and the on-demand
#    runbooks in each shipped language. Match backticks so prose cannot pass
#    a missing class accidentally.
WAKE=internal/hqwake/wake.go
PLAYBOOKS="$(find internal/hq/playbook -mindepth 1 -maxdepth 1 -type d | sort)"
CLASS_DOCS="$(ls docs/cli.md docs/cli.*.md 2>/dev/null | sort -u)"
[ -n "$PLAYBOOKS" ] || { note "no seeded playbook languages found"; fail=1; }
[ -n "$CLASS_DOCS" ] || { note "no cli doc found"; fail=1; }
for c in $(grep -oE 'Class[A-Za-z]+ += +"[^"]+"' "$WAKE" | sed -E 's/.*"([^"]+)"/\1/' | sort -u); do
  for d in $CLASS_DOCS; do
    grep -qE '`'"$c"'(`|·)' "$d" || {
      note "wake class '$c' is not in $d's class table"; fail=1
    }
  done
  for pb in $PLAYBOOKS; do
    grep -qE '`'"$c"'(`|·)' "$pb"/*.md || {
      note "wake class '$c' is not taught in the seeded playbook ($pb)"; fail=1
    }
  done
done

# 8. Retired vocabulary must stay retired. Each entry names the change that retired it, so
#    the list is an audit trail rather than a pile of greps nobody dares delete from — and
#    an entry can itself be retired once its change is forgotten. Scoped per entry: the
#    file that DOCUMENTS a retirement legitimately contains the token (AGENTS.md's
#    代码位置对照 table maps the Swift migration's deleted paths on purpose).
#
#    token · retired-by · files exempt (space-separated, "" = none)
#    Searched: the docs that describe CURRENT behavior. openspec/changes/** is excluded on
#    purpose — a proposal must be able to QUOTE the thing it is retiring (this very change
#    does), and the same goes for the archive's audit trail.
DOC_TREE="docs AGENTS.md CLAUDE.md GEMINI.md README.md README.zh.md api openspec/specs"
retired_check() {  # $1=token  $2=retired-by  $3=exempt files
  for f in $(grep -rlF "$1" --include=*.md $DOC_TREE 2>/dev/null | sed 's|^\./||'); do
    case " $3 " in *" $f "*) continue ;; esac
    note "$f reintroduces '$1' — retired by $2"; fail=1
  done
}
retired_check '[gtmux] '        'hq-perception-v2 (the wake format is now `» gtmux·<class>`)' \
  'openspec/specs/chat-transcript/spec.md'
retired_check 'internal/menubar/' 'the Swift migration v0.0.11 (the package is gone)' \
  'AGENTS.md'
retired_check 'hq-feed' 'retire-perception-spool (the spool daemon and its command are gone)' ''
retired_check 'feed-degraded' 'retire-perception-spool (the wake class retired with its raiser)' ''
retired_check 'gtmux share code' 'share-link-is-the-code (a link carries its own code; `share link` prints both forms)' ''

# ── the mobile What's New notes are GENERATED, not authored twice ─────────────
#
# mobileapp/src/releaseNotes.ts is produced by mobileapp/scripts/gen-release-notes.sh from
# the per-version archive in mobileapp/release-notes/. Nothing enforces that at build time,
# and re-running a *version* script is not an obvious part of "edit the release notes" — so
# the drift is checked by REGENERATING and diffing. Byte-exact, and none of the un-escaping
# guesswork that comparing a TS string literal back to its source would need.
#
# Not a jest test on purpose: reading the archive needs Node's fs, and the mobile tsconfig
# deliberately limits itself to jest types so APP code cannot reach for Node APIs.
NOTES_TS="mobileapp/src/releaseNotes.ts"
NOTES_GEN="mobileapp/scripts/gen-release-notes.sh"
if [ -f "$NOTES_TS" ] && [ -f "$NOTES_GEN" ]; then
  if ! bash "$NOTES_GEN" | diff -q - "$NOTES_TS" >/dev/null 2>&1; then
    note "$NOTES_TS is stale vs mobileapp/release-notes/ — run mobileapp/scripts/set-version.sh"
    fail=1
  fi
fi

# ── …and a stamped version that CHANGED the app must say what changed ─────────
#
# The check above enforces CONSISTENCY (the generated file matches the archive). It was
# green on 2026-08-09 while the app shipped 0.48.0 with three user-visible changes and no
# notes for any of them: the commander updated, opened What's New, and saw 0.47.0 and
# 0.45.13 — every version except the one being run. Consistency is not COVERAGE.
#
# The rule: the stamped version may legitimately have no notes of its own — the app version
# follows the gtmux tag, so most stamps cross a CLI-only release the app never shipped, and
# repeating the previous bullets under a second heading is worse than saying nothing. That
# is true ONLY while the app itself is unchanged. `<newest>.srchash` records the app the
# newest notes describe; if the live sources no longer hash to it, the skip is not a
# CLI-only crossing, it is a release with nothing to say for itself.
#
# Fails OPEN on what it cannot establish (no archive, no recorded hash — every entry
# written before this gate existed): a gate that guesses is worse than one that abstains.
APP_VER_TS="mobileapp/src/version.ts"
HASH_SH="mobileapp/scripts/appsrc-hash.sh"
if [ -f "$APP_VER_TS" ] && [ -f "$HASH_SH" ]; then
  stamped="$(sed -nE "s/.*APP_VERSION = '([^']*)'.*/\1/p" "$APP_VER_TS")"
  newest="$(ls mobileapp/release-notes/*.en.txt 2>/dev/null |
    sed -e 's|.*/||' -e 's|\.en\.txt$||' | sort -Vr | head -1)"
  recorded="mobileapp/release-notes/${newest}.srchash"
  if [ -n "$stamped" ] && [ -n "$newest" ] && [ "$stamped" != "$newest" ] && [ -f "$recorded" ]; then
    if [ "$(bash "$HASH_SH")" != "$(cat "$recorded")" ]; then
      note "mobileapp is stamped $stamped but the newest release notes are $newest, and the app has CHANGED since those notes — write mobileapp/fastlane/metadata/*/release_notes.txt for $stamped, then re-run mobileapp/scripts/set-version.sh"
      fail=1
    fi
  fi
fi

# N. Icon size floor (DESIGN §16). Icons kept coming out smaller than the text beside
#    them — twenty-two sites at 8–11pt when this was written — so the floor is checked
#    rather than remembered. It reads the DECLARED point size only: it cannot judge
#    optical size, or whether an icon is large enough for its context. That stays a
#    reviewer's call; this just stops the floor being crossed by habit.
#    StatusBadge is exempt by design (§16.5) — it is a drawn shape, not an icon, and it
#    is not an Image(systemName:), so it never matches here.
#    It follows the MODIFIER CHAIN, not the line: a first version grepped single lines
#    and so read `Image(systemName: "magnifyingglass")` followed by `.font(…size: 9…)`
#    on the next line as compliant — a gate that is green whatever the code does.
small_icons="$(find macapp/Sources -name '*.swift' -print0 2>/dev/null | xargs -0 awk '
  # A SwiftUI modifier chain is the declaration plus the following lines that begin
  # with a dot. Track one from each Image(systemName:) and report a size below 12.
  /Image\(systemName:/ { chain = 1; start = FNR; buf = "" }
  chain && (FNR == start || /^[[:space:]]*\./) {
    buf = (buf == "" ? $0 : buf " " $0)
    if (match(buf, /\.font\(\.system\(size: ([0-9]|1[01])[,)]/)) {
      print FILENAME ":" start ":" buf; chain = 0
    }
    next
  }
  { chain = 0 }
' || true)"
if [ -n "$small_icons" ]; then
  note "icons below the DESIGN §16 floor of 12pt:"
  echo "$small_icons" | sed 's/^/  /'
  fail=1
fi

# N+1. A text CHARACTER used as an icon (DESIGN §16.1). Its ink has nothing to do with
#      its point size — "⌕" at 13pt read smaller than the 12pt placeholder next to it.
#      Each entry names what it should be instead.
for pair in "⌕:magnifyingglass" "✕:xmark" "⚙:gearshape"; do
  ch="${pair%%:*}"; sym="${pair##*:}"
  if grep -rn "Text(\"$ch\")" macapp/Sources 2>/dev/null | grep -q .; then
    note "DESIGN §16.1: '$ch' is a text character used as an icon — use Image(systemName: \"$sym\")"
    fail=1
  fi
done

# N+2. Every path that types into a pane and submits must be a KNOWN one. The draft
#      guard has been written three times — for `gtmux send`, for the wake nudge — and
#      each time a NEW writer appeared later without it. HQ's session rotation typed
#      `/clear` straight into the composer, landed on a half-written `%11 `, and
#      submitted `%11 /clear` as an instruction (2026-08-29). A guard that has to be
#      remembered gets forgotten, so a new writer now has to be declared here, which is
#      a reviewer asking "does this one ask dispatch.BoxEmpty first?".
writers=$(grep -rn "tmux\.Paste(\|tmux\.SendText(\|tmux\.SendKey(" internal --include='*.go' \
  | grep -v '_test\.go:' | grep -v '^internal/tmux/' \
  | grep -v ':[0-9]*:[[:space:]]*//' \
  | cut -d: -f1 | sort -u)
# terminalkeys.go is explicit authorized interactive input (including Return and
# Ctrl+M), like serve.go's legacy controls. It never pastes automated text. Requiring
# an empty composer here would prevent the editing/navigation the user requested.
known="internal/app/adopt.go
internal/app/agent_resume.go
internal/app/oneshot.go
internal/app/plainsend.go
internal/app/send.go
internal/app/serve.go
internal/app/spawn.go
internal/app/terminalkeys.go
internal/dispatchbridge/dispatchbridge.go
internal/hq/hq.go
internal/hq/agyquota_live.go
internal/hq/launchtarget.go
internal/hqnudge/hqnudge.go"
new_writers=$(comm -23 <(echo "$writers") <(echo "$known" | sort))
if [ -n "$new_writers" ]; then
  note "a new path types into a pane — it must ask dispatch.BoxEmpty (or go through dispatch.PasteAndSubmit) before submitting, then be added to the list in this script:"
  echo "$new_writers" | sed 's/^/  /'
  fail=1
fi


# N+3. Every gtmux path must resolve $HOME through internal/state, which is where the
#      guard lives that keeps a test off the operator's real home.
#
#      That guard shipped on 2026-09-09 with a comment calling state the "one chokepoint
#      every gtmux path goes through". It was not: twenty-three files read $HOME on their
#      own, including the ones that install hooks into ~/.claude/settings.json and write
#      serve's device roster and the pairing credentials. The claim was never checked
#      because nothing could check it, so the guard covered the two paths its author had
#      in mind and the rest kept the door open.
#
#      This is that check. A new resolver has to come here to get past it, which is a
#      reviewer asking "should this one be reachable from a test?".
if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  resolvers=$(git ls-files -z --cached --others --exclude-standard -- '*.go' \
    | xargs -0 grep -ln 'os\.Getenv("HOME")\|os\.UserHomeDir()' 2>/dev/null \
    | grep -v '_test\.go$' | grep -v '/node_modules/' | sed 's|^\./||' | sort -u)
else
  resolvers=$(grep -rln 'os\.Getenv("HOME")\|os\.UserHomeDir()' --include='*.go' cmd internal relay 2>/dev/null \
    | grep -v '_test\.go$' | grep -v '/node_modules/' | sed 's|^\./||' | sort -u)
fi
if [ "$resolvers" != "internal/state/state.go" ]; then
  note "these resolve \$HOME outside internal/state, so the test guard there cannot see them — route them through state.Home():"
  echo "$resolvers" | grep -v '^internal/state/state.go$' | sed 's/^/  /'
  fail=1
fi


# N+3b. Every path under gtmux's two roots is built in one place: internal/state for the
#       CLI (state.Dir, state.ConfigDir), Paths.swift for the menu bar app.
#
#       Twelve Go files and ten Swift call sites joined ".config/gtmux" or
#       ".local/share/gtmux" by hand. When tunnel-url moved from the config root to the
#       data root (openspec change `diagnostics`), each of them was a place the move could
#       be missed, and the Swift ones were a second copy of the layout the CLI already
#       owned. Messages that SHOW a path to the user are prose, not a path being built, and
#       are not matched: only filepath.Join pieces in Go and non-comment Swift code are.
handjoined=$(grep -rnE '"\.config", "gtmux"|"\.local", "share", "gtmux"' --include='*.go' internal cmd 2>/dev/null \
  | grep -v '_test\.go:' | grep -v '^internal/state/' || true)
swiftjoined=$(grep -rnE '\.config/gtmux|\.local/share/gtmux' --include='*.swift' macapp/Sources 2>/dev/null \
  | grep -v '/Paths\.swift:' | grep -vE '^[^:]+:[0-9]+:[[:space:]]*//' || true)
if [ -n "$handjoined$swiftjoined" ]; then
  note "these build a path under ~/.config/gtmux or ~/.local/share/gtmux by hand — use state.Dir()/state.ConfigDir() (Go) or Paths (Swift):"
  printf '%s\n%s\n' "$handjoined" "$swiftjoined" | grep -v '^$' | sed 's/^/  /'
  fail=1
fi

# N+3c. A surface learns a component's state from its status file, never by reading a
#       log. The pairing window decided "the tunnel is down" by matching three phrases
#       in cloudflared's log, for either backend, so a Direct user's verdict came from a
#       tunnel they were not running (openspec change `diagnostics`). status/tunnel.json
#       replaced it; this keeps a log from becoming a data source again. The menu bar app
#       is the surface that reads files on this Mac.
#
#       Written-down exception: Updater.swift names the detached installer's output file.
#       It learns success or failure from gtmux-update.status (the exit code) and shows
#       the log's last line to the user as the failure's wording, never as the state.
logreaders=$(grep -rnE '\.log"' --include='*.swift' macapp/Sources 2>/dev/null \
  | grep -vE '^[^:]+:[0-9]+:[[:space:]]*//' | grep -v '/Updater\.swift:' || true)
if [ -n "$logreaders" ]; then
  note "the menu bar reads a log file — read the component's status (status/<component>.json) instead:"
  echo "$logreaders" | sed 's/^/  /'
  fail=1
fi

# N+4. Bilingual user docs ship as PAIRS.
#
#      AGENTS.md: "USER DOCS ARE BILINGUAL, and both halves ship in the same PR… If you
#      add a new USER doc, it is born as a pair." That lived only in prose, and a doc born
#      single would have read as fine to every gate here.
#
#      It is the same hole this file kept finding on 2026-09-09 from the other side: the
#      wake-vocabulary check above, and internal/docs, each opened one half of a pair and
#      called it the docs. Enforcing the pairing is what stops the next checker from
#      having only one half to open.
#
#      SUBJECTS ARE FOUND, exceptions are written down. Every docs/*.md and README*.md is
#      a user doc unless it is named below; the list is maintainer logs, which change
#      constantly and which nobody reads to learn the product (AGENTS.md states this
#      boundary). An entry here shrinks coverage deliberately and visibly, which is the
#      whole difference between an exception list and a list of things to check.
# The store's lock-screen screenshot is DRAWN, and it reads the card's own numbers rather
# than copying them (mobileapp/scripts/widget-tokens.mjs). This is the half a drawing
# cannot do for itself: if a band is added, removed or reordered in the widget, every
# number still parses and the drawing is quietly out of date — so the ORDER is pinned here.
if [ -f mobileapp/scripts/widget-tokens.mjs ]; then
  node mobileapp/scripts/widget-tokens.mjs --check >/dev/null || {
    node mobileapp/scripts/widget-tokens.mjs --check 2>&1 | head -4
    note "the Live Activity card moved but the store's drawn screenshot did not"
    fail=1
  }
fi

# Design docs are pairs too (2026-09-13). The dated logs below are history, not authority,
# and stay single-language on purpose — see AGENTS.md "DESIGN DOCS ARE BILINGUAL TOO".
#
# So are the scenario guides (guides-into-repo, 2026-10-08): docs/guides/*.md moved here from
# the ccy.dev site, which now renders them, so this repo is their only source and a guide
# born single would ship single to the site as well. The glob is one level deep on purpose:
# docs/guides/img/SOURCES.md is the screenshot provenance list, a maintainer record, and
# stays out of the pairing.
SOLO="docs/test/AUDIT-2026-09-28.md docs/test/CODEX-SESSION-PATH-SCAN-2026-10-15.md docs/TROUBLESHOOTING.md docs/release-signing.md docs/appstore-shots.md docs/appstore/privacy-policy.md docs/design/ITERATIONS-2026-06.md docs/design/AUDIT-2026-09-07.md docs/design/REVIEW-mobile-01.md docs/design/HANDOFF-mobile-2026-06.md docs/design/DECISIONS-FOR-CCY.md docs/design/RESEARCH-prior-art-2026-06.md"
for f in README.md docs/*.md docs/design/*.md docs/guides/*.md docs/test/*.md docs/appstore/*.md docs/android/*.md mobileapp/ANDROID.md mobileapp/DISTRIBUTION.md; do
  [ -e "$f" ] || continue
  case "$f" in *.zh.md) continue ;; esac
  case " $SOLO " in *" $f "*) continue ;; esac
  base="${f%.md}"
  [ -f "${base}.zh.md" ] || {
    note "$f has no Chinese twin (${base}.zh.md) — user and design docs are born as pairs; if this is a maintainer log or a dated record, add it to SOLO in this script"
    fail=1
  }
done
# And the other direction: a translation whose original was renamed or deleted is a doc
# nobody will ever update again.
for f in README.zh.md docs/*.zh.md docs/design/*.zh.md docs/guides/*.zh.md docs/test/*.zh.md docs/appstore/*.zh.md docs/android/*.zh.md mobileapp/ANDROID.zh.md mobileapp/DISTRIBUTION.zh.md; do
  [ -e "$f" ] || continue
  base="${f%.zh.md}"
  [ -f "${base}.md" ] || { note "$f has no English original (${base}.md)"; fail=1; }
done
for f in $SOLO; do
  [ -f "$f" ] || { note "SOLO names $f, which does not exist — the exception outlived its file"; fail=1; }
done

# The knowledge base is ONE leaf (hq-knowledge-engine): every read or write of the ledger
# and the candidate spool goes through internal/knowledge. A file in internal/hq that names
# either file as a string literal is ledger logic that leaked back into the supervisor —
# the exact scattering the extraction removed. Prose in the seeded playbook mentions the
# files inside backticks, which is why the match wants the closing double quote.
leaked="$(grep -lE '\.ledger\.jsonl"|\.pending-distill\.jsonl"' internal/hq/*.go 2>/dev/null | grep -v _test || true)"
[ -z "$leaked" ] || {
  note "ledger logic outside internal/knowledge — route it through the knowledge package: $leaked"
  fail=1
}

# And the import side of the same boundary (mine never imports knowledge; knowledge
# imports nothing above the leaves), on the transitive imports. A violation fails here.
# A toolchain that cannot list the module (none, or older than go.mod on the macOS job)
# is reported and skipped: internal/knowledge's boundaries test runs the same script in
# `go test`, so the Linux test job enforces it either way.
if $source_only; then
  : # Reported above; this mode makes no claim about compiled import boundaries.
elif command -v go >/dev/null 2>&1; then
  rc=0
  boundaries="$(GOTOOLCHAIN=local ./scripts/import-boundaries.sh . 2>&1)" || rc=$?
  if [ "$rc" -eq 1 ]; then
    note "import boundary broken:"
    printf '%s\n' "$boundaries" | sed 's/^/    /'
    fail=1
  elif [ "$rc" -ne 0 ]; then
    echo "design-check: import boundaries not checked here (go list failed); go test checks them"
  fi
else
  echo "design-check: no Go toolchain here; go test checks the import boundaries"
fi

# Five surfaces (docs/design/SURFACES.md): an in-flight proposal that changes user-visible
# behaviour says what it does on EACH of terminal (incl. remote attach), menubar, phone,
# iPad and web — done, not applicable (why), or deferred to whom. The gate checks that the
# section exists and all five names appear; whether the answers are right is the reviewer's.
# Archived changes predate the rule and are not checked.
for prop in openspec/changes/*/proposal.md; do
  [ -f "$prop" ] || continue
  case "$prop" in openspec/changes/archive/*) continue ;; esac
  grep -q '^## Surfaces' "$prop" || { note "$prop has no '## Surfaces' section (docs/design/SURFACES.md)"; fail=1; continue; }
  sec="$(awk '/^## Surfaces/{f=1;next} /^## /{f=0} f' "$prop")"
  for name in '终端|terminal' '菜单栏|menubar' '手机|phone' 'iPad' 'Web|web'; do
    printf '%s' "$sec" | grep -qE "$name" || { note "$prop: Surfaces section does not mention ($name)"; fail=1; }
  done
done

# Change hygiene (AGENTS.md "Historical consistency"): openspec/changes/ holds only work
# still in flight. The 2026-10-03 audit found 7 of 12 "in-flight" changes already merged,
# their spec deltas never synced into openspec/specs/. Two shapes did it:
#  - every task checked, the change never archived;
#  - a last task like "open a PR and merge after CI passes". The PR doing the work can never
#    tick it, and after the merge nobody came back to tick it and archive.
# So: the PR that finishes a change archives it (`openspec archive <id>` also applies the
# delta), and a merge/CI step is never a task. What stays in changes/ has real work left,
# such as an implementation step or a manual acceptance on a device.
for chg in openspec/changes/*/; do
  [ -d "$chg" ] || continue
  id="$(basename "$chg")"
  [ "$id" = "archive" ] && continue
  dup="$(find openspec/changes/archive -mindepth 1 -maxdepth 1 -type d \( -name "$id" -o -name "*-$id" \) 2>/dev/null | sort | head -1)"
  if [ -n "$dup" ]; then
    note "openspec/changes/$id duplicates archived change $dup — remove the orphaned in-flight directory"
    fail=1
  fi
done
for tasks in openspec/changes/*/tasks.md; do
  [ -f "$tasks" ] || continue
  case "$tasks" in openspec/changes/archive/*) continue ;; esac
  id="$(basename "$(dirname "$tasks")")"
  open="$(grep -cE '^[[:space:]]*- \[ \]' "$tasks" || true)"
  checked="$(grep -cE '^[[:space:]]*- \[[xX]\]' "$tasks" || true)"
  if [ "$open" = 0 ] && [ "$checked" -gt 0 ]; then
    note "openspec/changes/$id: every task is checked — archive it in this PR: npx @fission-ai/openspec@2.2.0 archive $id --yes"
    fail=1
  fi
  proc="$(grep -nE '^[[:space:]]*- \[ \].*([Oo]pen (a )?PR|[Ww]ait for (green )?CI|after CI pass|[Mm]erge after)' "$tasks" || true)"
  if [ -n "$proc" ]; then
    note "openspec/changes/$id/tasks.md: a PR/CI/merge step is not a task (the PR doing the work can never tick it) — drop it, and archive the change in the PR that finishes it: $proc"
    fail=1
  fi
done

# Harness-agnostic repo instructions (AGENTS.md + thin CLAUDE.md/GEMINI.md pointers)
# and cross-harness OpenSpec skills (.agents/skills + .claude/skills).
python3 scripts/workflow_guard.py || fail=1

# Code comments are English (AGENTS.md "CODE IS ENGLISH"): a quoted Chinese report may stay,
# Chinese prose may not. The rule and its one heuristic live in the script.
python3 scripts/check-comment-language.py || fail=1

# UI Craft guard (docs/design/UI-CRAFT.md): prevent recurring visual-craft regressions in Web UI.
python3 - <<'PY' || fail=1
import re
import sys
from pathlib import Path

errors = []
for doc in ("docs/design/UI-CRAFT.md", "docs/design/UI-CRAFT.zh.md"):
    if not Path(doc).is_file():
        errors.append(f"missing UI craft standard doc: {doc}")

app_js = Path("internal/server/web/app.js").read_text(encoding="utf-8")
style_css = Path("internal/server/web/style.css").read_text(encoding="utf-8")

# 1. No bare Unicode fold triangles in interactive fold headers (.pb-chev-fold or .tree-win).
for lineno, line in enumerate(app_js.splitlines(), 1):
    if ("pb-chev-fold" in line or "tree-win" in line or "wh.innerHTML" in line) and any(
        ch in line for ch in ("▸", "▾", "▴", "◂")
    ):
        errors.append(f"internal/server/web/app.js:{lineno}: interactive fold header uses bare Unicode triangle instead of SVG icon")

# 2. Bordered tab bars (.hq-hub-tabs) must not have padding-top: 0 hugging the header divider.
m_tabs = re.search(r"\.hq-hub-tabs\s*\{([^}]+)\}", style_css)
if m_tabs:
    body = m_tabs.group(1)
    if re.search(r"padding\s*:\s*0(?:px)?\s+\d+px", body) or re.search(r"padding-top\s*:\s*0(?:px)?\b", body):
        errors.append("internal/server/web/style.css: .hq-hub-tabs has padding-top: 0 (hugs header divider)")

# 3. No separate button.pb-session override stripping border-bottom or opaque sticky background.
for m in re.finditer(r"button\.pb-session\s*\{([^}]+)\}", style_css):
    body = m.group(1)
    if re.search(r"background\s*:\s*transparent\b", body) or (
        re.search(r"border\s*:\s*0\b", body) and "border-bottom" not in body
    ):
        errors.append("internal/server/web/style.css: button.pb-session override clobbers .pb-session border-bottom or sticky background")

if errors:
    for e in errors:
        print(f"ui-craft-check: {e}", file=sys.stderr)
    sys.exit(1)
PY

if [ "$fail" = 0 ]; then
  note "OK — status palette matches DESIGN §9; architecture invariants hold; knowledge base is one leaf; icons meet the §16 size floor; specs valid; CLI commands documented; wake vocabulary taught; retired vocabulary stays retired; pane writers declared; \$HOME resolves through state; gtmux paths built in one place; surfaces read status, not logs; user, guide and design docs are paired; mobile release notes generated; proposals name all five surfaces; finished changes are archived; code comments are English; UI craft guards hold"
else
  exit 1
fi
