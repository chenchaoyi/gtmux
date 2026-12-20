# Design: End-to-End Runtime, Cross-Surface UX & UI Craft Hardening

## Context
Two production telemetry findings from `gtmux logs --since 1d --level error` plus cross-platform code and UI Craft audits revealed systemic boundary issues where state was snapshotted too early or compared across unsynchronized clocks:
1. `dispatchbridge.DispatchIO` read `resume.LoadLive(loc)` before `dispatch.Deliver` pasted `[gtmux session binding]`, freezing `codexSession == ""` for freshly spawned Codex panes.
2. `hqnudge.drain` verified two-frame `boxEmpty` under `hqinput.WithLock`, then called `attemptLegacyWake` → `deliverPayload`, repeating two more 300ms color-capture sleeps inside a short-lived agent hook budget.
3. Web and Mobile `isDoneReceiptRetired` compared `Date.parse(turn.time)` (server clock) against `Date.now()` (client clock) and `convTurns.length > priorConversationalTurns` (which increases when older pages prepend via `Load earlier messages`).
4. macOS `CommandPaletteKeyRouter` routed unmodified `1..9` keystrokes to waiting panes while the search `NSTextField` held first responder.

## Decisions
1. **Lazy Codex session binding lookup in `DispatchIO.Events`**: Re-read `resume.LoadLive(loc)` inside `dio.Events` whenever `codexSession == ""` so the confirmation poll immediately observes `codex.binding.confirmed` written on first prompt submit.
2. **Single `boxEmpty` check per locked wake delivery**: Trust the `drain`-level reachability check already performed under `hqinput` lock instead of repeating two redundant 300ms sleeps before `paste`, cutting wake delivery latency below harness hook timeouts while keeping `dispatch.BoxEmpty` authoritative.
3. **Tail-turn identity (`priorTailTurnKey`) for command receipt retirement**: Record the identity key (`session_id + time + prompt`) of the trailing non-command turn once transcript state is loaded. Prepending older history pages leaves the tail key unchanged, and clock skew between host and client never triggers false retirement; appending a new tail turn retires settled `done` receipts immediately regardless of clock offset.
4. **Modifier-gated waiting replies (`⌥1..9`) in macOS Command Deck**: Plain digit keys `1..9` always insert into the Command Deck search input; `⌥1..9` triggers quick option delivery when a `.waiting` pane with numbered choices is selected.
