# Design: Storage Migration Resilience, Zero-Reboot Doctor UX, and CLI Polish

## 1. APFS `st_dev` Reboot Resilience Without Weakening Containment

macOS APFS volumes can receive a new kernel `st_dev` across reboots while preserving inode numbers (`st_ino`), file types (`st_mode`), and ownership (`st_uid`). Persisting `st_dev` in `.storage-layout-transition.json` and `terminal-input-cutover.json` and comparing `actual.Dev == expected.Dev` causes false identity mismatches after reboot.

All managed markers and stores reside inside `state.Dir()` on one filesystem:
- **`internal/state`**: Introduce `managedRootDev() (uint64, bool)` via `os.Lstat(Dir())` and `sameManagedObject(actual, expected layoutEntry) bool`:
  - Requires `expected.Inode != 0`, `actual.Inode == expected.Inode`, and `actual.Mode == expected.Mode`.
  - Requires `actual.Dev != 0` and `actual.Dev == rootDev` (falling back to `actual.Dev == expected.Dev` only if `Dir()` cannot be read).
  - Used in `checkWorkflowActive`, `verifyPurposeMarker`, `layoutEntryLocation`, `removeLayoutMarker`, `retireWorkflowLayout`, and `checkWorkflowTree` (which validates descendants against live `rootDev`).
  - Intra-transaction atomic file rewrites (`publishWorkflowJournal`, `retireLayoutJournal`) continue comparing live `proof.file` within the same process execution.
- **`macapp/Sources/GtmuxBar/Paths.swift`**: `lstat` both `root.path` and `.storage-purpose`; require `mark.st_dev == rootStat.st_dev && UInt64(mark.st_ino) == expected.Inode && expected.Dev > 0`.
- **`internal/agentclient/input_store.go` & `internal/app/dsh_terminal_plugin.mjs`**: Compare `target.dev == root.dev && target.ino == saved.ino` and `marker.dev == root.dev && marker.ino == savedMarker.ino` (while still requiring `saved.dev` to be non-empty in the JSON schema).

## 2. Server-Mode `sleepguard` Path Awareness & Safe Purpose Cutover

`/Library/Application Support/gtmux/sleepguard.sh` is world-readable (`0755`) and embeds `STATE='<path>'` and `REVOKE='<path>'`. Because `sleepguard.sh` runs as `root` and executes `/bin/rm -f "$STATE" "$REVOKE"`, gtmux MUST NEVER place a user-writable directory symlink at `~/.local/share/gtmux/server-mode`.

Instead:
1. **`servermode.GuardWatchedPaths()`**: Bounded read (`<=16 KiB`) of `GuardScriptPath` extracting `STATE='...'` and `REVOKE='...'`.
2. **`servermode.GuardStatus()`**: When both `GuardPlistPath` and `GuardScriptPath` exist, `Healthy` is `true` only when `GuardWatchedPaths()` matches current `StatePath()` and `RevokePath()` (or when custom test paths have no script contents to parse? No: tests that stub `guardScript` or test `GuardStatus` — check `servermode` tests so we don't break unit fixtures!). Let's verify `internal/servermode/*_test.go` before writing `GuardStatus`!
3. **`servermode.Revoke()`**: Writes `RevokePath()`, and if `GuardWatchedPaths()` names a legacy `revoke` path strictly inside `state.Dir()` with no symlinked parent components, writes that legacy `revoke` file too so `gtmux awake off` always works without a password.
4. **`doctorPurposeFix`**: On a forward migration where `servermode` is active (`OwnedByGtmux && SystemDisableSleep`) or `GuardWatchedPaths()` points to legacy `server-mode`, `doctorPurposeFix` informs the user, calls `servermode.Disable()` after confirmation (standing down the old root `sleepguard` cleanly via its unprivileged `revoke` marker before moving `server-mode`), completes the migration, restores LaunchAgents and `Gtmux.app`, and if `awake` was previously active, offers `[Y/n]` to re-enable `servermode.Enable()` on the new path.

## 3. Zero-Reboot `doctor --fix` Orchestration

- **Owned bridge refresh**: Before checking `purposeDesktopCompatibility()` in `doctorPurposeFix` (and `doctorStorageEntry`), automatically refresh an installed owned DSH bridge via `refreshDSHBridge` when outdated, so users never hit manual `gtmux install refresh-owned --agent dsh` friction.
- **Direct entry outside `tmux`**: In `doctorStorageEntry`, when `!tmux.InTmux()` and `interactiveFix` is invoked with eligible legacy purpose data (`status.Workflow == "workflow-grouped"`, or `status.Mode` in `{"flat", "grouped"}` with `HasLegacyPurposeData`), route directly to `doctorPurposeFix` instead of falling into `doctorFix` (which requires a live `tmux` server).
- **Menu-bar App lifecycle**: `checkStorageProcesses` accepts an optional `allowMenuBar bool` (or `menuBarPIDs`). Pre-confirmation checks allow `GtmuxBar` to be running; once confirmed, `doctorPurposeFix` records whether `GtmuxBar` was running, quits `Gtmux.app` gracefully (`osascript` quit + bounded poll / `SIGTERM` to owned `GtmuxBar` PIDs), verifies zero remaining writer processes via `checkStorageProcesses(servicePIDs)` before moving any files, and relaunches `Gtmux.app` (`open <bundle>`) after `ops.finish`.
- **Copy cleanup**: Replace all 7 "after reboot" strings across `doctor_*.go` and `helpdata.go` with accurate standalone-terminal, tmux-stopped instructions.

## 4. CLI Flag Safety, Help Unification, and Bilingual Polish

- **`tunnelself.go`**: Replace `confirm(...)` with `confirmRisky(...)` on `[y/N]`.
- **`internal/hq/eventscmd.go`**: Return exit `2` with bilingual stderr on missing/invalid flag values (including malformed `--since`), keeping exit `0` strictly for `-h`/`--help`.
- **`internal/app/app.go` `--lang`**: Parse both `--lang=<en|zh>` and `--lang <en|zh>` before `--`, emit bilingual stderr on invalid values across all commands (including `codex`), and preserve post-subcommand `--lang` tokens for `hq` (non-`workspace`) and `knowledge`.
- **Subcommand flag guards & `limits --agent`**:
  - Reject unknown `-*` flags with exit `2` in `hooks.go` (supporting `--agent=<key>` and `uninstall --agent auto`), `restore.go` (supporting `--resume-agents <mode>` and validating `<mode>`), `focus.go` (anchoring `^%[0-9]+$`), `new.go`, `adopt.go`, `menubarapp.go`, `capturecmd.go`, `send.go` (single-dash options before `<pane>`), `servermodecmd.go` (duplicate subcommands), `logscmd.go` (`--level` validation), and `doctor.go` (`--yes` without `--fix`).
  - Accept `-y`/`--yes` in `gtmux install app` and `gtmux uninstall app`.
  - Add `--agent` / `--agents` filtering to `gtmux limits` and show wallet-only balances when `Windows` is empty.
  - Ensure `-h`/`--help` exits `0` cleanly on `relay <verb>`, `artifact [<verb>]`, `hq workspace [<verb>]`, `knowledge <verb>`, `opencode`/`codex` (even when target CLI is not installed), and `version`, while `gtmux help <unknown>` exits `2` with nearest-command hints.
- **Bilingual (`--lang=zh`) polish**: Pass `--lang=` to child `gtmux doctor` processes (`doctorreport.go`, `doctor.go`); localize `awake` tier/power/exit reason display, `resource` summary units, `agents` running vs working labels, `reap` human-mode bullets, `relay`, `artifact`, `devices`, `share`, `follow`, `config`, and storage doctor errors.
