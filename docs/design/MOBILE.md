# gtmux mobile design supplement (app icon · agent icons · visual rules)

> This file is the design-layer supplement for the mobile app, meant to be read alongside the engineering blueprints:
> - `mobileapp/README.md`: current build setup; `mobileapp/SPEC.md` preserves the early blueprint as history.
> - `api/contract.md`: the HTTP/SSE `v0` contract.
> - `mobileapp/src/ui/theme.ts` · `StatusBadge.tsx`: tokens and the status badge (authoritative).
> - `docs/design/DESIGN.md` §0 to §3: the status language (shared by all five surfaces, see `SURFACES.md`).
>
> Visual reference: `docs/design/mockup/gtmux-mobile.dc.html` (interactive; four screens + push + icons).

The mobile app is gtmux's phone and iPad form (one app, two shells: compact / regular, §5): the desktop's remote companion. A phone cannot run tmux, so the app is a pure consumer of
`gtmux serve`, reached over a LAN, tunnel or VPN. It supports monitoring, terminal input,
focus and push; guest access is limited by the server's grants. The read-only MVP belongs
to the early blueprint, not the current scope.
Its status language is identical to the menu bar's: colour + shape + glyph, where colour encodes status only and never an agent's identity.

---

## 1. App icon (gtmux mobile)

The brand motif is the pane grid: a 2×2 grid with the top-right cell lit cyan `#06B6D4`, meaning "the pane that is focused / waiting on you". Dark ground, restrained, legible at small sizes. **The app icon shows no status count** (that is the menu-bar status item's job).

### Construction

- Full-bleed square canvas; rounding is left to the iOS squircle mask (preview the design at ~22.5% corner radius).
- Background: `linear-gradient(160deg, #262B36 0%, #0E1016 100%)`, with a 1.5px inner highlight along the top
  `inset 0 1.5px 0 rgba(255,255,255,0.08)`.
- Grid: centred, about 58% of the icon's width; 3 neutral cells `rgba(255,255,255,0.22)` + the top-right cell in cyan
  `#06B6D4` (with a soft outer glow `0 4px 14px rgba(6,182,212,0.5)`); the bottom cell spans both columns.
- Grid layout (matches the brand logo):

  ```
  ┌──────┬──────┐
  │ 中性 │ 青色 │   ← 右上点亮
  ├──────┴──────┤
  │    中性     │   ← 底排跨两列
  └─────────────┘
  ```

  (neutral · cyan, top-right lit; the bottom row spans both columns.)

### iOS 18 variants (required deliverables)

| Variant | Background | Grid |
|---|---|---|
| Default | `#262B36→#0E1016` gradient | neutral white 22% + cyan |
| Dark | `#000000` | neutral white 16% + cyan |
| Tinted | `#1A1A1D` | monochrome: neutral white 30% + bright white 85% (the system tints it) |
| Light | `#EEF0F3→#DADDE2` gradient | neutral black 16% + cyan |

### Export

The full iOS size set 20 to 1024 (@2x/@3x): notification 40, settings 29, spotlight 20, home 60,
App Store 1024. Redraw each size from vector (the grid is plain rectangles + rounded corners) rather than downscaling, so the grid does not smear at small sizes.

---

## 2. Agent icons (the row avatar)

Every radar row starts with an agent avatar that tells you *which tool* it is (Claude Code / Codex / Gemini …).

### Rules

1. `Agent.icon` is a hint from the Mac. When it is nonempty and a client is available,
   `AgentAvatar` requests `/api/icon?agent=<agent name>` with authentication; it does not open the Mac's path on iOS.
   The server prefers icons embedded in the CLI, then falls back to an installed app or image path.
2. Official marks are bundled in `assets/agent-icons/` solely to identify agents, the documented
   exception to the earlier no-bundling rule. gtmux does not redraw third-party marks;
   [the provenance record](../../assets/agent-icons/SOURCES.md) lists each file's agent and owner,
   and states that the repository owner supplied the icons from official vendor sources.
   With no hint/client, or after a failed fetch, the app shows the neutral letter mark.
3. The fallback is a neutral letter mark that identifies the tool:

   | agent | mark | agent | mark |
   |---|---|---|---|
   | Claude Code | `CC` | Cursor | `Cu` |
   | Codex | `Cx` | Crush | `Cr` |
   | Gemini | `G` | Amp | `Am` |
   | Copilot | `Co` | Cline | `Cl` |
   | opencode | `oc` | others | first 2 characters of the name |

4. Colour still belongs to the status badge alone: the avatar container stays neutral (`surface` ground); agents are never colour-coded.
5. One failed fetch proves nothing. Every row of the same agent requests the same URI, so "this row shows a letter mark while its neighbour shows the icon" never means the agent has no icon; it means one request did not land (measured 2026-08-29: on 4G, 14 Claude rows with identical `icon` hints from the Mac, one of them a letter mark). A failed fetch gets bounded retries
   (800ms / 2.5s / 6s); while waiting, show the letter mark (never an empty square); only after all three fail is it a conclusion. A changed `Agent.icon` is a new question and inherits no earlier verdict.

### Avatar container (app-icon style)

- 34pt, a rounded square with radius 9 (a rounded square rather than a circle, because the rounded square signals "an app icon goes here"),
  `overflow:hidden` so square official icons sit naturally; a 16pt status badge overlaps the bottom-right corner.
- `AgentRow.tsx`:

  ```tsx
  <AgentAvatar agent={agent} size={Size.avatar} radius={Size.radiusAvatar}
    bg={pal.surface} fg={pal.fg2} border={pal.divider} />
  ```

> `AgentRow` uses the shared `AgentAvatar`; `theme.ts` supplies the dimensions above.
> The illustration here is the current component call, not a separate icon-loading implementation.

---

## 3. Radar interaction (the list)

### Loading and genuine empty states

The session list owns a current-client successful snapshot independently of stream connectivity. Before its first valid response, show the existing branded loader and **Loading sessions**; do not publish a zero tally or an empty tutorial. URL/credential changes cannot borrow a previous client's list, counts or errors. Demo explicitly declares its supplied snapshot.

A successful unfiltered worker-empty list shows **Start with a session**, the existing gated New session action and the browser's stable short Dune opening-epigraph excerpt with [publisher attribution](https://sites.prh.com/dune/read-an-excerpt). It does not claim there are no underlying tmux panes. A waiting-only filter, access refusal, expired share, timeout or failed read never becomes this playful state. Error feedback stays concise and offers a 44pt retry/connection action; guests retain their owner-granted scope.

Keep same-client cached data and last-update time during refresh/failure. Reject malformed successful bodies rather than inventing an empty list. One bounded read lane covers the full response for 15 seconds, coalesces an in-flight burst into one trailing refresh and retires late/cancelled answers. A manual pull ends when its requested read settles or 15 seconds from the tap expires, including time queued behind a background read. Its owner token isolates later actions and client changes; releasing feedback does not cancel shared background/trailing reads. There is no decorative 600ms timer. Existing foreground/reconnect/idle cadence, two-401 confirmation, non-revoking403 behavior, badges and Live Activity rules stay unchanged. Both shells use the same reader/palette.

The regular shell's unselected main area consumes the same read state, even with its sidebar hidden. Only a successful list can show the welcome or **Select a session**; the sidebar keeps the excerpt so the main area does not repeat it. Cached list-read errors retain their notice, last-update time and applicable action across SSE reconnection until a current read succeeds. Use an amber freshness notice: **Session list is out of date**, **Saved sessions · updated …** and Retry. Background reads leave Retry available. An explicit retry shows **Updating session list…** with the shared brand loader in its disabled action; its busy state ends at that action’s result or click deadline, even if another automatic read follows. Transport and access failures retain their existing reasons and permission boundaries.

### Collapsible sections (must be discoverable)

Every status section header is a tappable collapse bar. Discoverability is a hard requirement, so a small chevron on its own is not enough:

- Left: the section name (red for waiting, neutral otherwise) + a count bubble (`surface` ground, stroked, radius 9).
- Middle: a `0.5px` rule stretches the header across the full width.
- Right: explicit text `Hide / Show` + an arrow in a circle (expanded ▼ points down / collapsed ▶ points right, `rotate(-90deg)`).
- The whole bar has a press highlight (`style-hover` → `rowSel`).
- The count bubble stays when collapsed, so a folded section still tells you how many it holds. The state can persist (kept on next launch).

### Separation between sections

Between adjacent sections (except before the first) sits a divider slot: a `9px` gap filled with the page background + a `3px` heavy rule along its top
(dark `rgba(255,255,255,0.16)` / light `rgba(0,0,0,0.16)`). "Needs you / working / idle" then read as separate blocks at a glance instead of one continuous column.

### Everything else

- A "waiting only" filter; pull to refresh; initial `GET /api/agents` + SSE-driven refetches.
- Top bar: the title is the way to switch Mac (2026-10-05, servers-reachability). It reads `● <name> ⌄`: the connection dot (live / reconnecting / offline, with its server-mode ring) leads the name, a brand-coloured chevron follows it, and the whole run is one target into the Servers page. A grey ⇄ square between the name and the dot went unnoticed. Right side: the buttons and a gear into Settings.
- A waiting row: faint red ground + the red square·double-bar badge + a single pulse.
- The two top-bar buttons each own a 40pt square and never overlap (2026-08-16). They used to be "14pt between the icons + a 10pt hitSlop on every side of each", so the two hit areas overlapped by 6pt in the middle, and the overlap belongs to whichever renders later: aiming at the right half of "all panes" opened Settings. Adjacent buttons are judged by their hit areas; the visible spacing between icons says nothing about where a tap lands.
- The list for picking a pane for a link has the same shape as the pane browser: grouped by session, every row led by `%N`, then the task name (2026-08-16). It was a flat list of task names, so two panes running the same project in two different sessions looked identical once truncated, and the user had nothing to tell which one they were authorising. An authorisation screen least of all can run on "probably this one": the id is the anchor and the name only annotates it, and that matters more here than anywhere.
- The list must say where it ends, and draw it rather than write it (added 2026-09-05, revised 09-06).
  It used to stop at the last row with empty space below, which reads as "still loading". The first fix was a line of small text,
  `end of list` / `到底了`, a lowercase English fragment lying under a clean list: it has to pick a capitalisation and it has to be translated, and neither decision has a good answer. It is now a short centred rule: no case, no translation, and it reads as "that's all" in every language. The rule must be short; a full-width rule is just another row divider.
  Only when a section is collapsed does it name the hidden rows, e.g. `11 sessions in collapsed sections`, so the count explains folding rather than implying failed discovery.
  It does not report the total otherwise: this list's total differs from the fleet's total (the chief of staff sits on the floating disc), and a footer saying 16 under a top bar saying 17 sends the reader hunting for the one that got away.
- Two variable-width things on one line need separate budgets (2026-09-05). The secondary line is "text + branch pill": the text was `flexShrink: 0` and the pill compressible, so a long rate-limit error on that line squeezed the pill to zero width. A zero-width pill does not disappear; it is its own padding and stroke, an empty little white capsule on screen.
  Now the text yields first and the pill keeps its natural width, capped at half the line; whichever is too long ellipsises within its own budget.
  Also, when a row reports a failure, that sentence owns the secondary line (no branch attached): trading "resets Aug 28 at 11pm" for a branch name swaps out the wrong half; the branch is still there on the long-press card and in Detail.
- A status word appears only when nothing else is already saying it: offline and "access denied" each already have a full-width banner directly above, so writing `⊙ offline` in the top bar too says the same thing twice while squeezing the Mac's name into an ellipsis and the buttons together. Only "reconnecting" has no banner, so it keeps its text. The status dot is always there.

### Long-pressing a row = what the row could not fit + the things you can do in one step (2026-08-29)

The row clamps the task to one line for density; the long-press exists to give back what was clamped. It used to open a system Alert
showing the agent name + the task, both already on the row being pressed, so a deliberate 350ms gesture bought a sentence you had already read.

A bottom card, four blocks, each shown only when it has something to say:

1. The header is the anchor, one line. `session · %N`, with status + duration + project·branch on the line below.
   The title does not name the agent (2026-09-03): the avatar already says which tool, the row's second line already says where, and spending the largest type on the page on something the reader knew before pressing is this card's most expensive waste.
   Identity no longer gets its own colour block either; that read like a system diagnostic rather than something you can act on.
2. What it is doing. The full task (untruncated), the full error text, background work. This is why the card exists, so it follows the header directly, ahead of every action.
3. What can be finished from this row (reordered 2026-09-03). The first version was ordered by "easy to implement": open, copy the jump command, jump on the Mac, view changes. Three of the four are worthless to a reader holding a phone, away from the Mac:
   "open" is what tapping the row already does, the copied command has nowhere to be pasted, and a jump only makes sense with a person at the Mac.
   The phone's use here is unblocking, so the order follows that:
   - Answer it (only when `waiting`): fetch `/api/options`, lay out the agent's own 1/2/3 text as buttons,
     ahead of every action. Digits are sent as keystrokes, never pasted (a numbered menu recognises keys; pasting a "1" selects nothing).
   - Jump on the Mac: second, never last (corrected 2026-09-03). The first version pushed it to the bottom on the grounds that a jump is useless away from the Mac, but the real usage is the phone as the Mac terminal's remote control, one of gtmux's founding capabilities (`terminal-jump` is a capability in its own right). It is also the only action whose meaning is the same in every state. In sixth place, below the task text, it fell straight off the phone's screen and read as "this feature is gone".
   - Let it continue / Interrupt it / Ask the chief of staff: the things most often said to an agent.
   - View changes (when there is a repo): the read-only one goes last.
4. The actions are a group of icon-led list rows (2026-09-03) in one rounded container with hairline dividers; four separately bordered cards would compete with each other instead of reading as a menu.
   - Icons are drawn as vectors (`react-native-svg`), never faked with text characters: `▶` and `■` differ in ink, optical weight and baseline in the body font, and a column of them looks like a ransom note. Shared 24 viewBox / 1.7 stroke.
   - Every action must say exactly what it sends. "Continue" is a label, and a label is no contract; the subtitle reads
     `sends "continue" and Enter`, `sends Esc, stops the current turn`, `switches the Mac's terminal to %N`.
     The reader's first question is "what does this button actually do", and a label cannot answer it.
5. Feel: spring entrance (never a linear slide) + press feedback. The entrance may run only once: the radar re-renders every 1.5 seconds, and putting the `agent` object or an inline callback in the effect's dependencies makes the card re-spring while you are looking at it (measured: one re-entry per render). The dependency is `pane_id` only; everything else goes through a ref.
   Haptics were not there at the time (they need a native module; listed separately). Superseded: §4 "feedback has three layers" added `Haptics.swift` on 2026-09-10.
6. Nothing else. **No irreversible operations**: the long-press only opens the card; doing anything takes a second deliberate tap inside it, and the heaviest of those merely interrupts a turn (the next "continue" brings it back). No kill, no reap, no clearing a session. Nor anything Detail already has (the input box, font size); those are one tap away.

Four kinds of row each tell their own truth (the easiest place in this block to get wrong): the radar holds agents inside tmux, sessions sensed outside tmux, and ordinary panes the user pinned. They used to pop up identically, and for the latter two the result was wrong rather than merely abbreviated:

- A session outside tmux: state plainly "sense only"; jump/copy are greyed with a reason. Simply hiding them makes people think they missed something; showing them dead is worse.
- A watched ordinary pane: give `%N` and its command, and no agent status; it has none, and writing "idle" is inventing a fact.
- An errored session: the error text is the most important thing on the row, and it is precisely the one that got truncated.

### The "all panes" browser (`PaneBrowserScreen`, entered from the ▤ in the radar header)

Confirmed HQ identity uses `role:"supervisor"` from the pane producer, with the radar join as an older-core fallback. Its session header and supervisor row show a neutral HQ badge. The legacy default `HQ`/`hq` displays as `Gtmux HQ`; custom names and raw collapse/focus keys are preserved. Searching the displayed name finds HQ, and filtering for a sibling shell does not remove the group’s HQ identity.

The radar stays agent-first; the full set of tmux panes lives on this separate full screen (same red line as DESIGN §16: **never flattened into the radar**).
Session cards fold (the header carries a status rollup and still speaks when folded), the search field is always present, tapping a row opens Detail.

The identity rules are shared verbatim with the menu bar and the browser (tmux-id-surface, 2026-08-14): the id is the anchor, the name only annotates.

- The row begins with `%N` (the pane's tmux id) rather than the shifting `w.p` coordinates. Tapping it copies `gtmux focus %N`
  and echoes `✓ copied` in place (a phone has no other feedback; a successful copy and a dead tap look the same). That tap belongs only to the id: the whole row still means "open this pane" (a nested touchable swallows the parent's onPress, which is exactly the behaviour wanted).
- Window bands (`@id name`) are inserted for every session, including single-window ones (reversed 2026-08-14: the old "save a row" was counting rows instead of reading the tree; a single-window session put its panes directly under the session header, and the indentation meant something different from everywhere else). The session header always lists all its window ids (more than 5 fold into `+N`); a folded session must still say what it contains.
- The secondary line does not name the agent (the icon already does); only genuinely supplementary things like the directory remain.
- Indentation must actually indent: pane rows sit inside a window band, so their left margin must be larger than the band's (26 vs 22).
  It was once the other way round, rows at 14 and bands at 22, the child further left than the parent, so on the phone it read as a flat list while the menu bar was a tree, and the two screens did not look like one product. The band's ground is a faint value of the text colour (neutral grey at 10%) rather than `surface`: in the light theme `surface` is pure white and the page is `#F2F2F7`, so the band would be brighter than the content it groups, the opposite of a ground tint. A 7pt gap sits above the band and outside its ground; it is separating two windows.
- All panes uses the Mac pane browser’s vertical rectangle expand/compress metaphor. Its 44pt button owns its hit area without overlapping adjacent actions. Search uses a 20pt vector magnifier inside a 44pt focus action; the input and keyboard shortcut keep the existing search behavior.
- Search understands ids: `%23` / `@17` / bare digits all match.
- An agent row's first line says "what it is doing" (the task the radar already derived) rather than the agent's name: when six panes are all called "Claude Code", the name carries no identity; the avatar already does.
- Until the first read of the list lands, the page says it is reading (2026-09-15: 「点击 all panes 后需要增加 loading screen」). It used to open blank under the header until `/api/panes` came back, and a blank list is indistinguishable from "no panes". Now the list area carries `ui/LoadingMark` with "Reading panes on <machine>" beneath it, and the header's count line reads "reading…" instead of "0 panes · 0 sessions" (a zero on a machine with twenty panes is a false statement). The mark leaves the moment the rows arrive and never shows for an empty result; the empty statement is for that.
- A failed read is not an empty machine (2026-10-06). `client.panes()` used to return `[]` when `/api/panes` failed, so the page said "No tmux panes" about a Mac it had not reached. It now throws, and the page keeps the two apart: before any read has landed, the list area says "Could not read the panes on <machine>" with "Trying again every few seconds" beneath, and the count line says "could not read"; after rows have landed, a failed refresh keeps them and adds " · not refreshed" to the count until a read lands. The Detail neighbor strip, the other caller, keeps its last strip on a failed read instead of emptying it.

---

### New session on the paired Mac (2026-10-01)

`NewSessionAction` is shared by radar and All panes. Only a paired owner in a live connection can use it; guest and demo hide it. The empty radar offers a labelled action. The form identifies the active Mac and contains one optional name, Cancel and Create and open; it starts no agent and accepts no command or path.

The icon-only toolbar action uses `fg2`, matching adjacent controls in both themes on phone and iPad. The labelled empty-radar action uses the brand accent. Both retain press feedback and reduced opacity when disabled.

Compact canvases use a bottom sheet; regular canvases use a centred form capped at 480pt. This focused form is a regular-canvas exception to the bottom action-menu rule. Use `surface` for the sheet, `raised` for the input, point-based height caps, safe areas and a keyboard-aware ScrollView. Focus the input when shown; controls remain reachable with the keyboard, landscape or large text. Target 44pt actions.

Creation locks submission and dismissal until a result. Inline errors preserve the name. Uncertain delivery retains the same request ID and canonical name, offering Retry and Check sessions; no automatic retry. Success closes the form before Workspace selects the exact returned pane in Terminal. All panes refreshes on a result/list check. Unmounting on a server switch discards callbacks, so a late result never opens a pane on another Mac. No successful result is inferred from a lost response.

### Historical native launch host

A valid optional `launch_host` displays the harness and observed host (for example,
`Codex · sample-client`). An unconfirmed native client without host evidence displays
`Codex · External session`. Conversation details show the host observation time and
retain “Current input client unconfirmed”; the host never changes action permissions.
All detection belongs to the Go core, with no consumer-side ancestry lookup. See
[agent integrations](agent-integrations.md#where-an-external-conversation-was-launched)
for extraction and privacy limits. The observation can be old; it is not current ownership.

## 4. Detail interaction (pane view + input)

### Terminal history while reading

The human Terminal viewer includes up to 2,000 lines of existing pane scrollback even when an alternate screen is active; the native renderer keeps its 1,000-line safety bound. This does not create history that the terminal never retained. Machine current-state and delivery-verification captures keep their alternate-screen isolation. While the reader is away from the live tail, polling holds the displayed text and cursor rather than replacing that snapshot after a timer. Returning to the tail or tapping the existing live arrow applies the latest pending frame and resumes following. An active text selection remains protected.

### Long-pressing a row: feedback has three layers (2026-09-10)

A long-press on a radar row gives feedback on three layers: a haptic at the moment of recognition, motion in the row while it is held, and a menu that grows out of the row. The card it opens (`RowSheet`) used to give no feedback at all: the row faded to 0.6, and 350ms later a menu sprang up from off-screen.
All three layers were missing, and missing any one of them still reads as "no feedback":

- A medium impact at the moment of recognition. This is the shared language of long-press menus on iOS, and the app had not a single vibration before.
  A small native module was written for it (`ios/GtmuxMobile/Haptics.swift`), no third-party dependency; this repo already writes its own native modules. It also exposes a lighter selection tick for the remote control-key row; haptics are easy to overdo.
- During the 350ms of holding, the row must move. The whole row eases from 1.0 to 0.965 (`ui/pressFeel`), so the finger can see it "charging";
  letting go midway springs it back, which is itself the answer "didn't take". It runs on the native driver, because the radar re-renders every 1.5 seconds.
- The menu grows out of the row instead of flying in from off-screen: the rise distance shrank from 420 to 280.
- Native sessions have no tmux pane id. The sheet's entrance uses the radar row's composite identity, so a native long press also completes its rise; keying the animation by pane id alone left the short native sheet below the screen with only the dim backdrop visible.

### A sheet's container cannot be a Touchable (2026-09-10)

A sheet's containers may not be accessibility elements: the layer that only swallows taps is a `View` + `onStartShouldSetResponder`, and the tap-outside-to-close layer keeps its Touchable with `accessible={false}`.

The long-press card used to be wrapped in two Touchables: the outer one for "tap outside to close", the inner one merely swallowing taps so the close did not fire.
A Touchable is an accessibility element by default, and iOS collapses an element's whole subtree into it, so VoiceOver could reach only "this card": no action inside it, and no body text either. It took a real press through Appium to notice: a driven long-press could not find a single action row.

- The inner one exists only to swallow taps; it became a `View` + `onStartShouldSetResponder`, which is no element.
- The outer one must be tappable, so it stays a Touchable but with `accessible={false}`.
- Do not use a container's testID as the proof that "the sheet is open": neither container is an accessibility element now. Ask instead
  "is a given action present", which is exactly the thing that actually needs to be true.

### A sheet is a surface above the page, and it sits on the bottom edge (2026-09-20)

Two defects in the long-press card hid each other, reported as 「长按的弹起窗口跟后面的重叠起来不容易分辨出来」.

The card was painted `bg`, which is the page colour. On a dark page the scrim cannot make up the difference: 45% black over `#0D0D0F` lands on `#070708`, six levels out of 255, so the only thing marking the card's top edge was a hairline at 9% white. A scrim dims TEXT well and dark backgrounds not at all, so on this theme the separation has to come from the surface itself.

The palette therefore has a third neutral step. The page is `bg`, a sheet is `surface`, and a control inside a sheet is `raised` (`#2A2A2E` dark, `#F2F2F7` light). Measured on an iPhone 17 Pro: the page behind the scrim reads luminance 6, the sheet 28, a control in it 42. Every bottom sheet follows this (long-press, snippets, history, attach). A card that sits on the PAGE keeps `surface`, which is what `raised` is a step above.

The second defect: `maxHeight: '82%'` resolved against the card's own wrapper rather than the screen, because the wrapper carrying the entrance transform has no height of its own. The card came out at 82% of its own content and floated 77pt above the bottom edge, clipping its last action. A sheet's cap is in POINTS now, from `useWindowDimensions`. The rule generalises: a percentage height means what you expect only when every ancestor up to the screen has a definite height, and an animation wrapper usually does not.

### Send recovery

Detail and HQ use one compact neutral recovery row beside the composer: a short cause, one-line held message and 44pt actions. Avoid a large warning frame or a permanent claim that the session is waiting. Only a known native question code identifies a reply requirement from the last attempt; older generic “asking” text and unavailable input state stay neutral. HTTP 401/403 retain their distinct pairing/input-access recovery.

An explicit Retry keeps the row mounted with Retrying and disabled actions until the actual result. It reuses the original send ID; captured duplicate or stale callbacks cannot send again, change target or restore another session. Edit clears the old notice and opens the held message in the composer, appending to newer text while preserving staged attachments. Authority refusals use this same append-only restoration, and editing an already restored message only focuses the editor without appending again. The row offers no force-send or automatic replay. A history-only view offers editing without a retry action. Scope changes hide and invalidate temporary recovery immediately; existing draft, native input and receipt guards remain.

### Chat send confirmation

Temporary chat echoes track a send-specific baseline of matching prompt timestamps/occurrences, rather than comparing only the transcript tail. A new matching occurrence retires the echo permanently; older identical text cannot acknowledge a repeated send. The temporary row preserves the actual queued/received/submitted receipt while the transcript lags; it does not claim execution. Local image paths and Codex image envelopes/normalized image links share one comparison rule with the browser; human text and attachment paths still have to match. Refused/failed sends use the existing failure bar, and late failures cannot clear another send’s echo. Scope changes clear temporary state. No automatic resend or claim of agent execution is added.

A transcript may contain both the original ordered image-path list and generated image links. Only complete, equal ordered inventories represent the same attachments; preserve repeated-file multiplicity, different paths/order, and all human prose. HQ and Detail suppress a newly recorded echo in the same committed render as the transcript, before passive state cleanup, so confirmation does not briefly render two copies. Older matching occurrences remain part of the send baseline.

Content-sized user bubbles seed native prose with a finite width, clamped by the parent. Percentage width alone makes Yoga resolve the bubble and its child against each other and can leave text at zero width indefinitely. TextKit's measured natural width then shrinks short bubbles; long messages retain their existing wrapping limit. Regression coverage resolves the rendered component styles with React Native's own Yoga sources, in addition to native text-layout checks.

### The chat says whose words these are (2026-09-20)

A prompt in the chat wore the reader's own person-battery, always. A session log records
what ARRIVED in a pane and never who caused it to arrive, so a message HQ relayed into the
commander's pane was drawn under his face, and his own history stopped telling him which
instructions were his 「对话里应该增加hq的角色，对于hq发的信息用hq自己的头像标识」.

gtmux performed the delivery, so gtmux can say. A served turn carries `from` when someone
other than the reader put that prompt there, and the chat draws it:

- **HQ** wears gtmux's pane-grid brand mark, also used by its participant profile.
  The sender caption retains the HQ name independently of the harness.
- **Another session** wears ITS agent's icon, the same one the radar draws on that row.
- **Everyone else is the reader.** Typed in the pane, sent from the phone, sent from the
  browser: all three are the person reading, and marking them would say "this was not you"
  about the one case where it was. Unmarked is also what an unattributable turn gets, so a
  history older than the journal renders exactly as it always did.

The mark is not the only cue. A short line under the bubble names the sender in words,
because an avatar alone asks the reader to know a mark they may be seeing for the first
time. Neither appears on an unmarked turn, so an ordinary conversation gains no chrome.

Chat and sender marks use the same resolved App Appearance palette. Foreground and background always change together, including nested readers and participant sheets.

While a turn is working, Detail asks for its conditional transcript every 2 seconds;
idle history stays at 8 seconds. The HQ console polls the same way while it is on screen,
every 4 seconds while HQ works and every 8 seconds when it is idle or waiting. Current Codex writes its visible progress as
`response_item` commentary before the final answer. Those messages are conversation
bubbles as they arrive, with tool calls between them. The raw terminal screen is an
opt-in preview: a compact Thinking / Working row retains elapsed time and has explicit
Show live view / Hide live view text plus a chevron. It starts collapsed in a new conversation, pane, source session or server. The
reader’s choice survives timestamp corrections and working/waiting/idle transitions
in that conversation as well as ordinary screen/transcript refresh. An open panel retains the authorized capture and reading position when work pauses or finishes. A rejected read or missing pane clears the capture. The expanded preview starts at 220pt where space permits. It sits above the composer and covers the conversation from the bottom, with the scroll position held in place. The grip shares the compact header with the working status and close action. Drag it up or down to resize within the space available after keyboard and orientation changes. Panel height sets the number of visible rows. At any height the reader can scroll through the latest 1,000 available capture lines, partitioned into bounded 32-row vertical text chunks (wrapping lines only past 320 cells) so native paragraph layers stay below GPU texture limits on Retina displays. While browsing, updates wait until the reader scrolls to the bottom or the entire held frame fits in the panel. Long lines scroll horizontally. The grip provides screen-reader increase/decrease actions, and the chosen height follows the same conversation scope as the disclosure. No output shows an
explicit empty state. The disclosure has a minimum 44pt target and an accessible expanded
state. Phone, iPad, Detail and HQ share the component. Waiting choices and the existing composer
remain independent, so required input is never hidden by this fold.
Native/read-only conversations without a terminal screen retain the quiet status row without offering an empty screen disclosure.

### Grouping the long-press menu: the groups were already in the data

The long-press menu is drawn in blocks by the group each action already carries, `answer / go / drive / look`. The view used to flatten all six into one block, so "Interrupt it"
(send Esc, stop the running turn) looked identical to "View changes".

- The order did not move at all. "Jump on the Mac" in second place was settled on 2026-09-03 (the phone is the Mac terminal's remote control; buried under five rows it reads as deleted). Grouping makes the difference visible; it does not re-queue.
- "Interrupt it" uses amber (`ERRORED_COLOR`, with the darker `#B45309` for text so it reads as a label on white rather than a warning badge).
  **Never red**: in this product red means only the "waiting on you" state, and using it as a button colour would collide with the status language.
- The header says one sentence. It was "waiting · 4 min", a status word and a duration joined by a middle dot;
  now it is "waiting on you for 4 min" / "running for 12 min" / "finished 3 min ago" / "errored, 10 min ago".
- "Answer it" was renamed "Write your own": the numbered options already form their own block above, and what this row really does is open the session so you can type.

### Collapsing the top chrome: chrome is an overlay (redone 2026-09-10)

The top chrome (the header + the neighbour bar + the controls row, the segmented control and the tool keys on one line, see below) is an overlay: it floats above the scroll view, slides out with `translateY` when collapsed, and the scroll view's frame never changes. One driver folds all of it away while reading history to give the height back to content, and brings it back at the live tail; the content carries a constant top inset (`topPad` = the chrome's height), so the oldest line can still slide out from under the chrome.

The mechanism took three versions to get right, and every defect in those three versions came from the same decision: collapsing by *animating the chrome's height*, so the scroll viewport changed with it.

- The viewport is precisely the measure of "am I at the live tail"; collapsing changed the answer, and the answer asked for the opposite action. Measured on a device: three reversals, 117pt of travel before it settled (「回到底部的时候会跳来跳去」, "it jumps around when returning to the bottom", 2026-09-05).
- When the viewport grows at its top edge, the content shifts up by the same amount: 115pt in 200ms that nobody asked for (「屏幕会向上弹跳一小段」, "the screen bounces up a little", 2026-09-09).
- Keeping the content still during the collapse means writing `contentOffset` every animation frame, and those writes cannot win under a finger:
  the pan gesture's next frame overwrites them with its own displacement, so scrolling appears stuck at the fold point (「到了折叠的地方就会停住」, "it stops where the fold is", 2026-09-10);
  changing to "collapse after the gesture ends" trades that for a late collapse (「遮掩、收回延迟感比较大」, "the hide/retract feels laggy", same day).
  The same writes also cut short a running `scrollToEnd` animation: that is the "tap the back-to-bottom arrow, the top flashes and retracts, and you never reach the bottom".

The judging rules were sound in every version, so the fix had to be in the geometry, and the chrome now does not participate in layout. With the geometry constant there is nothing to compensate, nothing to fight and no loop; `gap` means the same thing before and after a collapse.
That deleted three things: the layer driving the offset, the gate waiting for gesture end, and the "threshold floats with chrome height" that existed only to outrun the loop. The fold now happens 72pt from the tail instead of about 250pt, the visible result of deleting the third.
What remains is hysteresis, still worth keeping: it stops a scroll parked near the threshold from flickering.

The chrome belongs at two edges (2026-09-16). The constant top inset is a band the chrome's height at the top of the content, and with the chrome folded it is blank. On a long session nobody reaches it; after a `/clear` the session is a few turns long, the top is one flick away, and the reader found half a screen of nothing above "Load the earlier session" with nothing to bring the chrome back (「这里一直卡在这里」). So the reading the fold rule gets (`liveEdge.edgeDistance`) is the smaller of the distance from the tail and the distance past the band's end: at the tail 0, inside the band 0, and the same 72pt fold line past either. A conversation short enough for both edges to be within the line never folds, which is right, since there is nothing to reclaim. The follow-the-tail logic still reads the tail alone.

- Expand: `gap ≤ 40`
- Collapse: `gap ≥ 72`
- In between: hold
- Anything measured mid-animation does not count (every frame of those 200ms describes a layout on its way somewhere else); ask again with the latest reading when the animation ends, because
  there will be no second scroll event once the finger is already up.

The collapse runs on `transform` + `opacity`, so it lives on the UI thread (`useNativeDriver`): however busy a live pane keeps JS, it cannot slow it down.

Companion rules:

- Child views report a distance, never a boolean; the host compares it against the thresholds.
- Following the live tail is the user's intent, and only the user can withdraw it (`stick`, in both layers).
- The "back to bottom" arrow may not announce a position it has not reached. It used to report `gap=0` the moment it was pressed; the host believed it, expanded the chrome, and the expansion's compensating write cut short the very scroll animation the press had started. Whether you have arrived is for the scroll's own frames to say.
- With both layers mounted, only the layer you are looking at may drive the chrome. Detail keeps both the chat and terminal layers in the tree for instant switching, so both were reporting: measured with the terminal 1300pt deep in history, the log alternated
  `gap=258` (terminal) and `gap=0` (the chat parked at its own tail behind it), and the chrome expanded on the chat's reading.

### Only three bands at the top (2026-09-09)

Detail's top is three bands: the title, the neighbour-pane bar, and one controls row with the segmented control on the left and the tool keys on the right. That is 115pt, 15% of the usable screen height, about 5 more terminal rows than before.

It used to be four bands: the title, the neighbour-pane bar, a full-width `Chat | Terminal`, and a tool row
`● server · Diff · A− · A+ · ⛶`. 155pt in all, 21% of the usable screen height, each with its own divider. The user said of the terminal page that "the top takes up too much space".

Two control rows were one row of controls wearing two dividers. The segmented control now moves into the left of the tool row (`segInline`,
sized to content, no longer full width; two targets of about 80pt, enough), the tool keys stay on the right. 40pt and one rule saved.
The row's labels follow the reader's text size up to the largest standard size (×1.35, `CHROME_MAX_SCALE`) and stop there: at the
accessibility sizes the switch broke "Terminal" over two lines and the keys ran off the right edge, taking ⛶ with them (simulator, 2026-10-05).
The terminal and the conversation keep scaling all the way. The same cap (`ui/textScale`) holds the radar's section count bubbles, and
the agent's letter mark draws to its avatar's size without following the text size, as `SenderAvatar` already did: at the largest size
the digits and the marks were cut off inside their boxes.

The connection indicator merges into the title's subline: a status dot leads `agent · status · pane`. This is a deliberate narrowing of D9
("server name + status dot"): while the link is healthy only the dot remains, and the subline's width goes to the words the reader actually came for;
when it is not healthy, the machine name and the status word both appear, exactly when "which Mac dropped" matters most.
The narrowing is written down here rather than left as a silent deviation.
A Mac that refused this phone (401/403) gets a red dot and "access rejected", the radar banner's words, and never "reconnecting": no retry brings
it back, only pairing again (2026-10-05; until then this subline and the server list both called it a network problem).
What follows from a refusal (2026-10-05, later). A send answered 401 offers "Pair again", not a retry that would be refused the same way,
and puts the text back in the box, where it stays as the pane's draft. A 403 is not that: the token is good and typing into that pane is not shared
with it (or the share went stale), which pairing again would not change, so the bar says so and the text goes back too. A guest link the Mac refuses
is forgotten, but only once confirmed: two reads in a row answered 401 (the server's answer to a revoked token on every route; a 403 never counts)
with nothing answered differently in between, a second read 3 s after the first; then the connection and what it showed are
removed and the app lands on the connection page (pairing, when nothing else is saved), as the spec always said. A read nothing answered never counts,
and an owner pairing is never removed this way: it keeps the banner. A stream left open on a quiet fleet cannot see a revoke (the Mac does not close it),
so while it is live and the app is in front, one read is made once a minute has passed with no successful one: a revoke shows within 75 s, at one
GET a minute on a quiet fleet and none on a busy one (`AgentsContext`, IDLE_CHECK_MS).

The collapse is now four blocks to three, but the rule is unchanged, and the tool row is included. It used to be the one band that did not fold, which made the sentence above ("one gesture, the whole top chrome folds together") untrue on screen. **Whatever folds must count towards
`chromeH`**: the thresholds derive from "the height being toggled", and a band that folds without being counted makes the oscillation `liveEdge` works to remove possible again. `detailChrome.test.ts` reads the source directly to guard this;
it guards structure, which a render test cannot see.

### "Still waiting on your call" moved to the top of the board (2026-09-09)

Both the phone and the Mac lift the board's "still waiting on your call" section to the very top, in waiting red, and draw nothing when it is empty.

It used to be a `###` under `## ① 现状` (current state), visible only after expanding the section above, and it is the only part of the whole board that belongs to the commander rather than to HQ.

The cost, stated plainly: this requires gtmux to own that heading. Every other heading on the board is a name HQ chose, and a surface can only lift a section it recognises. So the heading is written into `boardSeed` (playbook v36), matched in both the Chinese and English spellings (a board keeps the language it was seeded in); a board matching neither shows no band, an honest degradation rather than a guess.

Empty is the normal state, and empty is not drawn. The charter says so in as many words: a band that is always there gets ignored, and this section is the only thing on the board entitled to his attention.

The heading now lives in source in three languages (the Go seed, Swift, TS), exactly the shape that drifts;
`internal/hq`'s tests treat the Go seed as the reference and check the other two against it; change one without the rest and the build is red.

### A decision on the board is given from the item (2026-09-14)

Each item in the commander's section is a row (`boardSections.askItems` reads HQ's numbering and bold group headings; the group stays as a label) with **Tell HQ ›** at the right. Tapping asks the two things a commander says to a chief of staff: "Do as you suggest", offered only when the item carries a recommendation, sends 「态势板「还等你定的」第 3 条（…）：按你的建议办。」 at once; "Let me say…" closes the sheet and puts that quote in the composer with the cursor after it.

The section is a numbered list of decisions only he can make, and HQ writes its recommendation into most of them, yet the sheet was read-only, so answering item 3 meant closing it and typing "about item 3…" into the composer from memory (「没有直接处理告知 hq 的入口」). The quote names the item by HQ's number and first line, so HQ knows what was decided without re-reading. The board's text is untouched; the reply is the ordinary send. The Mac reader stays read-only by DESIGN §12's rule: a reply is driving, and driving lives here.

### The board must say how fresh it is (2026-09-09)

Both ends draw "updated N ago" under the board's title, from one pure function (`boardAgeText`).

The phone's situation board already said "updated 3 hours ago"; the Mac said nothing, yet `updatedAt` had long been in the Swift model, just never drawn. A stale board read as the current state is a failure mode with real cost:
it is HQ's understanding of the fleet, and the whole reason to open it is that the understanding can be trusted.

The banded copy is tested at every band's boundary rather than some convenient point in the middle;
a one-second-off boundary is exactly the kind of thing that looks fine in a screenshot. The Chinese is written on its own terms rather than word for word from the English: Chinese puts the time first.

### The menu bar's knowledge base: list and body side by side (2026-09-09)

The menu bar's knowledge base is a 292pt list on the left with the body on the right; window minimum width 520 → 700, default 640 → 820 (that 520 floor was for a single column).

The window is 640pt wide, yet the content was one column with 12pt padding; reading an entry meant leaving the list and coming back, a screen change for "what does this one say". That round trip is gone; the back control went with it (the list is beside you now), but the body keeps a topic-name line at its top: it says where the entry lives, which the list only implies.

The phone keeps drilling in. It has no width to split; its answer to the same question is the 1.0.6 one: backing out returns you to the same list at the same position.

Search follows the same rules as the phone (title/id/topic, case-insensitive, whitespace-tokenised with every token required), pinned by tests on both ends. One query must behave the same on both screens, or one knowledge base will feel like two.

### The knowledge base must be findable (2026-09-09)

Search. The knowledge base is searched by title, id and topic, case-insensitive; whitespace tokenises, and every token must match (two words narrow, they never widen). Until now, with 396 entries in 7 topics, the only way in was "you know which topic it is in", knowledge about the knowledge base rather than about your machine. Ids are searchable because HQ refers to entries by id when it dispatches work; that is what a person will actually paste.

While searching, the index gets out of the way: the index *is* the answer to "browse", and two answers on one screen is confusion. Clearing the input brings the index back. The search box appears only at the index level: inside a topic or an entry the question has already been narrowed.

The four lines of explanation under "waiting for you to take" collapse into "What is this ⌄". They describe the mechanism of promotion itself, worth reading once; left standing they are just height. It opens collapsed every time (by a reset on open rather than an initial value, so last time's open state does not carry over).

Name by action. "Retire this entry…" describes a mechanism; what you are really saying is that this lesson no longer holds, which is precisely what the dialog is about to ask you. Now the button and the question say the same thing.

### The HQ page is a report (2026-09-09)

The HQ page reads as a chief of staff's report: the three document doors are present from the first frame, the verdict sentence carries the weight of a conclusion, the three tabs are pills, and the quiet state says what is running.

The three doors are there from the first frame (2026-09-15: 「需要等一阵才分别出现…比较唐突」). Each door's first fetch used to decide whether its tile existed, so the row assembled itself one tile at a time in front of the reader. Now a door still on its first fetch is drawn in place with `ui/LoadingMark` (the fixed pane-grid brand mark with a cyan focus moving smoothly through its three panes) where the value will be; the value replaces it when it lands, and a door with nothing to show leaves no tile. The cycle stops when the mark unmounts, so the zero-animation-at-rest rule holds. It is the one loading placeholder in the app; use it wherever a value is on its way.

HQ's three documents are always present. Board / knowledge base / usage used to be GridRows inside a fold, and the fold `briefOpen` defaulted to `false`: open the HQ page and none of the paths to those three showed, with no other entrance on the phone. Now they are a permanent row of three small cards, each carrying its own live value (how fresh the board is, how many entries the knowledge base owes you, how much of the weekly quota). The card that owes you something uses waiting red, judged by the model's own
`owed` row, never by sniffing for digits in a string ("352 entries" is size; treating it as debt would cry wolf in the most ordinary state).

This overturns the old "documents and figures are rows of one grid, sharing a key column": a shared key column made them look like more readings, and a destination you have to lift a lid to discover does not work as a destination.

The verdict sentence needs the weight of a conclusion. 14pt → 17pt. It is the product of the whole page, and it weighed the same as the sensor readings below it.

The three tabs are three different things (a queue / a log / a conversation), and only the queue can be urgent. They became pills, and the selected one carries its own status colour: red when someone is waiting on you, neutral otherwise.

The decision card's buttons are 44pt (`paddingVertical: 8` with 13pt text came to ≈ 30pt, below the touch minimum), and the primary action "Open session" uses brand cyan; it is the thing you are actually there to do.

The quiet state must tell the truth. "Nothing needs your call right now." plus a screen of blank space is this section saying nothing in its most common state. Now it says nobody is waiting on you, then lists the threads running right now (they do not need you; they show where the time is going, and a tap goes in), with an "Ask HQ what's happening" underneath.

### The HQ page's top is an overlay too (2026-09-12)

(Compact shell and narrow regular main panes. With enough room for the inspector, the header is static and does not fold; see §5.)
The software keyboard takes precedence over scroll position through the same `useKeyboardChrome` hook as Detail. While it is visible, the floating header is hidden from drawing, hit testing and accessibility; secondary quick-command and task-summary rows are temporarily removed to leave room for input. The composer stays mounted, preserving drafts. Closing the keyboard restores the controls according to the current scroll position. Wide HQ panes retain their static header.

The HQ page's header (the verdict sentence, fleet counts, the three doors) and its section-tab row use the same mechanism as Detail's top chrome
(see "chrome is an overlay" above): one driver, both bands fold together, sliding out with `translateY`,
the scroll view's frame below unchanged, each of the three sections carrying a constant top inset (`chromeH` = header height + tab-row height).

It was changed a month after Detail. For that month the HQ page still folded by "animating height", so on this page the user hit the loop Detail had already cured: a light upward swipe folded the header, the viewport grew by the header's height, the conversation's distance from its tail shrank by the same amount, the judgement asked for the header back, the viewport shrank again, and it went fold, expand, fold, settling only after a swipe longer than the header in one go
(「轻轻滑动一下到上部折叠，会出现反复折叠展开来回换的现象，只有上滑比较大一截的时候才会稳定」, "a light swipe up to fold the top makes it fold and unfold back and forth; it only settles after a fairly big swipe"). An ordinary session page has no such problem, precisely because its chrome no longer participates in layout.

The two top-anchored sections (Your call / HQ's work) do not fold; their chrome scrolls away with the content. Their content reads downward from under the chrome, and a fold at 72pt would leave a blank strip of chrome-height-minus-72 above the first row (about 140pt measured in the simulator).
So in those two sections the chrome's `translateY` is bound directly to the scroll offset, clamped within its own height, tracking the finger on the UI thread, and it comes back when you scroll to the top; with no judgement there is nothing to flicker. Only the conversation area (pinned to the tail, reading history upward) uses the 72pt fold rule.

Two things on the way: the "HQ / fleet" toggle row in the HQ's-work section moved from above the scroll view into it (fixed above, it would either be covered by the overlay or leave a blank strip once the overlay scrolled away); and `ChatView` now pins the tail on content-size changes too
(the header measuring its height, or expanding the brief, both push the content down; someone following the tail should stay at the tail).
The structure is pinned by `hqChrome.test.ts`, the twin of `detailChrome.test.ts`.

### The neighbour-pane bar (tiered-pane-control)

At the top of Detail (below the header, above the segmented control) sits a horizontal neighbour-pane bar: the other panes of the tmux session this pane belongs to (`GET /api/panes` filtered to the same session).

Every chip carries an identity icon: an agent pane wears its official icon, an ordinary pane wears the `$_` letter mark that `AgentAvatar` falls back to,
the same recognition token as the radar row. Earlier it was two glyphs, `▸` / `›`, saying one thing with two symbols the reader had to learn first.

An ordinary pane needs a name, and its command name is the last resort (`api/types.paneLabel`). It used to print `command`, so three shells in one session were all called `bash`: true, but distinguishing nothing, and the reader is choosing one of these chips. The naming order is by "what this step says beyond the last":
`title` (someone named it deliberately; the core already drops a title equal to the hostname) →
`win_name` (unless tmux auto-renamed it to the command name, which is bash again) → `project` (which repo it is in; stable across subdirectories, and what people actually call it) → the last segment of `cwd` (when not in a repo) → `command` (still true, just the last resort). Tapping one = open that pane's Detail (any pane can be viewed / typed into; an ordinary pane is adapted via
`paneRowToAgent`). Hidden when there are no sibling panes or in full screen; a guest sees only the panes they were granted. On the desktop the "neighbours" are covered by §16's
pane browser (grouped by session); the phone uses this bar; both sit on the same `/api/panes` contract.

### The chat marks a break, not a minute (2026-09-21)

The chat labelled a turn whenever its formatted time differed from the turn above it. The label carries HH:MM, so "differed"
meant "a minute later", and a normal back-and-forth wore a timestamp above almost every turn. A mark that appears on nearly
every turn marks nothing: a reader scrolling back for where they left off had to read clocks rather than see breaks.

So a separator appears where the conversation actually stopped and started again, and nowhere else:

- the first turn that carries a clock, so the history has a beginning;
- a calendar day change;
- a gap of `SEPARATOR_GAP_MIN` (15 minutes) or more from the turn before it.

Fifteen minutes is long enough that a working back-and-forth shows none and short enough that a real pause shows one. It is
one constant (`time.ts`), and the rule is a pure function (`separatorLabels`) so the decision is testable without rendering.
A turn with no usable clock is invisible to it: it neither earns a separator nor breaks the comparison for its neighbours.

It is DRAWN as a break, the shape the commander pointed at 「参考一下这个样式分隔」: the label centred between two wavy
rules, not a bare line of grey text. The wave is an SVG path rather than a repeated glyph, because a wave character's
coverage and advance vary by font and this line has to look the same beside Latin and CJK. The rules are measured
(`onLayout`) rather than stretched: an SVG scaled to fill flattens or squashes the wave depending on the width it lands on.

The session seam (`/clear`, `/new`) keeps its own line and its own wording. It says a DIFFERENT conversation starts here,
which is not the same statement as "time passed", and the two can legitimately fall together.

### Handing a share link over (2026-09-21)

Creating a share link ended at a row in a list, with "copy link" and "read out a code" as peer buttons beside "revoke",
while the Mac flipped straight to a delivery panel 「app里创建share link的体验跟menubar差得比较远」. The phone now opens the
same panel, on create and again from the link's row.

Same shape as the Mac, not the same doors, and that difference is deliberate. The link is the headline: whole, selectable,
never shown in part, because the code is its tail and a truncated line loses exactly it. Under it, equal cards, each
captioned with its medium. But a Mac shows a QR because a Mac screen is a thing you point a phone at; a phone hands
something over through the system share sheet, which already holds AirDrop, Messages and everything else the owner might
reach for. So the phone's doors are Share · Browser (copy link). There is no Terminal door (2026-10-07): since #1372 the
serve refuses a share link a terminal, because a terminal reaches the whole tmux session, not only the shared panes, so a
`gtmux attach` command here would always fail. Copying is silent, so the door says "Copied" for a moment, and the verb
shrinks rather than truncates.

Nothing here says how to deliver it. The row that offered to "read out a code" was instructing the owner in their own
hand-off 「read it out这种指令很蠢」, and it is gone from both surfaces.

### Terminal rendering (narrow-screen adaptation)

- Data: `GET /api/pane` every ~1.5s. `/api/pane` uses `tmux capture-pane -e -p` (with ANSI SGR), so colour is preserved.
- Coloured output: the RN side maps escapes to coloured `<Text>` spans with a lightweight ANSI/SGR parser, matched to macOS
  Terminal's "Pro" dark theme: prompt `$` green, command names cyan, commit hashes yellow, PASS/✓/`ok`/diff `+` green,
  FAIL/diff `-` red, `Tool use:` magenta, box lines/selectors dim grey, `❯` selection green, body `#D6D6DA`.
  The palette aligns with `theme.ts`.
- Narrow-screen display: the terminal toolbar's neutral sliders icon opens the shared anchored menu with **Line wrapping**
  and **Text size** groups. **Wrap lines** (default) says “Use the screen width”; **Original width** says “Mac width; swipe
  sideways”. Wrapped text lines and straight lines with a horizontal arrow identify the two options, distinct from the
  settings entrance and sidebar controls. Each keeps its leading icon, with a reserved trailing slot for the current choice's checkmark and a neutral
  selected background; icons do not turn into checkmarks. Layout rows are at least 64 pt high and all actions have 44 pt
  touch targets. The menu uses two type sizes: 15 pt for its title, option labels and text-size controls; 12 pt for group
  captions and explanations. Only the title is semibold; option labels are regular and A− / A+ share the same medium
  weight and size. Headings and the text-size group align at 20 pt from the menu edge. A compact text-size row shows
  the current base size (10–24 pt, one-point steps) in primary text between A− and A+. These update immediately without dismissing
  the menu; the exhausted direction is dimmed and disabled.
  Both layouts and text-size limits have accessibility states and labels. The menu is 288 pt wide at most, stays inside
  safe areas and scrolls its body on short viewports; fixed menu text follows `CHROME_MAX_SCALE`. Server action menus
  retain their action-row style and deferred dismissal behavior. Phone and iPad share this component.
  Chat uses the same display icon, anchored menu and text-size controls; its menu omits line-wrapping choices.
  Switching modes retains the shared size and Terminal layout; a Terminal selection does not disable Chat's settings.
  The menu folds with the toolbar; full-screen retains the chosen layout, with no layout control over the terminal. Exit full-screen to adjust it.
  No bottom-left control or extra tail padding is reserved. The bottom-right jump-to-bottom remains.
  Wrapped rows fit the viewport; Original width keeps the Mac's physical row
  boundaries, indentation and colours, with horizontal scrolling. Its canvas includes the reported terminal columns, the widest
  captured row (counted in display cells), the cursor and the viewport; old servers without `cols` use the captured rows.
  Normal-screen history wider than a resized Mac pane remains readable. Alternate-screen captures contain only the current frame;
  frozen normal history is never joined to it. This does not join Codex's application-inserted line breaks or resize
  the Mac pane. Both modes retain the same vertical scroller and selection layer; polling keeps the chosen mode. On iOS, switching
  while reading history anchors the same captured line where possible. Active text selection disables layout and text-size menu changes.
  Original width does not recover bytes missing from Codex's truncated pinned prompt; that uses the separate full-prompt reader below.
  A `cols × rows · live` indicator remains deferred because row height is not reported.
- Codex's pinned prompt: Codex pins the prompt of the turn on screen to its top row as ONE row, newlines joined, cut to the pane
  width minus one cell with "…", and keeps it after the turn ends (Codex 0.160.0, measured in 60-column panes). When that row is
  recognised (`ui/codexPinned`: a Codex pane; a "› " row ending in "…" at the pane's right edge, read from the server's `cols`; a
  composer row below; exactly one of the ten latest logged prompts longer than the row and starting with it; the next row not
  continuing that prompt), the prompt has a compact entrance at the bottom of the Detail chrome (a one-line preview with an explicit height cap; a tap opens a separate safe-area reader with selectable full text, Copy and Done; a long press copies it; VoiceOver hears the first 160 characters as "this turn's prompt") and the row leaves the terminal. A prompt
  still being sent is not a candidate, so the bar never names a task Codex has not received. The bar folds with the chrome; its
  height is part of the terminal's top padding. Anything unrecognised, two prompts that open the same way, any other agent, full
  screen and the chat render exactly as captured. While the row is on screen but unexplained, the terminal (which otherwise
  leaves the log alone) refetches it at most every 4 s: Codex can move to its next turn without a status change.
- A short buffer must not go black: capture keeps the pane grid's trailing blank lines (the server keeps them for the bottom-anchored cursor row arithmetic,
  see `internal/tmux` CapturePaneColor), and the renderer must trim all-blank trailing lines before display (`term.ts renderView`:
  the cursor row is computed on the untrimmed array first, and trimming never cuts into the cursor's row); otherwise a large empty pane (200×50 with
  5 lines of content) or a `clear` leaves the tail-following scroll view parked in the blank region, and the whole screen is black.
- The cursor is placed in CELLS, by the same wcwidth the grid uses (`term.ts charCells`), never by character offset.
  `/api/pane` reports tmux's `#{cursor_x}`, a column, and a Chinese character is two of them. `cursorSpans` walked the
  line by character on the stated assumption that the cursor sits near an ASCII input line, which put the block one cell
  too far right for every wide character before it. Measured on a real pane: `❯ 发版后本地也更新一下` puts the cursor at
  column 22, one Tab moves it to 24, and the phone drew it at 32 — the position two Tabs would have produced, which is
  why it was reported as a cursor that moved twice as far as it should (2026-09-19). The cursor is spliced into the
  LOGICAL line before wrapping, so the splice and `wrapLine` have to measure by one ruler or they disagree on any line
  with a wide character in it.
- One way to turn a pane's raw text into lines: `term.paneLines` (normalize the glyphs, then parse the ANSI), never `parseAnsi` on its own.
  iOS draws U+23FA as a colour emoji where a terminal draws a plain monospace glyph, so the renderer swaps it for U+25CF. That fix was
  written once and reached from ONE of the three places that render a pane: the terminal view had it, the chat's Live card and the HQ screen
  did not, and both showed a colour dot sitting beside monospace text (2026-09-21). A rule that three call sites each have to remember is a
  rule that drifts, so there is one function and `src/ui/paneLines.test.ts` fails on a screen that calls the parser directly. The allowance is
  the renderer's own plumbing (`termLineCache`), which parses text NativeTerm has already normalized.
- Monospace font; show the last frame while offline.

### Terminal text selection (iOS 终端文本选中)

Selection/copy on iOS is a native implementation (Android keeps the flat `<Text selectable>` overlay untouched). After four
failed attempts (RN selectable gives only a menu; a UITextView overlay misaligns and stutters; a full-screen select sheet's estimates drift;
drag works only downward) the decision: a uniform grid + a self-implemented read-only subset of UITextInput, so the system selection UI (band +
two-way handles + loupe + Copy menu) draws directly on our own coloured rendering, with geometry entirely supplied by us → zero misalignment.
Design and verification record in `openspec/changes/archive/2026-08-08-mobile-native-term-selection/` (device acceptance 2026-08-08).

How it works:

- Stage 1 · the uniform grid (JS, `term.ts`/`NativeTerm.tsx`): every visible row has an explicit equal height
  `rowHeightFor(fs)` (1.6×; Menlo and PingFang CJK share it); logical lines are hard-wrapped by cell arithmetic in JS
  (`charCells` matches tmux one code point at a time: CJK and the emoji tmux draws wide (✅ ⭐ 🚀, measured on tmux 3.7b) = 2, text-default symbols (⚠ ✔ 🌡) = 1, selectors/ZWJ = 0. Every assigned code point in U+1F000–1FAFF was checked against Unicode 17; an unassigned one counts as 2 so a future emoji lands right (tmux draws those as 1 today). Grapheme clusters are not handled, so these still differ from tmux: a text-default symbol followed by U+FE0F (⚠️, tmux 2), a ZWJ sequence (👨‍👩‍👧, tmux 2), a combining mark (tmux 0), and zero-width format characters such as U+200B (tmux 0); `colsFor` capacity is conservative by −1, so a row is never re-wrapped natively by RN Text).
  Row geometry is then pure arithmetic, `row = ⌊y / rowH⌋`, and the char-wrap matches tmux's own wrapping.
- Stage 2 · the native layer (`mobileapp/ios/TermSelection/`): a transparent `TermSelectionView`
  absoluteFill over the row stack implements a read-only subset of UITextInput (positions/ranges/`caretRect`/
  `selectionRects`/`closestPosition`…; in-row x↔char uses the Core Text advance of a cached CTLine, the same shaping engine and the same font as
  RN Text, so the advance of a CJK fallback is measured rather than assumed to be 2×cell).
  System parts: band+handles = `UITextSelectionDisplayInteraction` (iOS 17+), loupe =
  `UITextLoupeSession`, Copy menu = `UIEditMenuInteraction` (en/zh). All gestures are self-driven: the activating long-press hangs on the
  outer scroll view; while inactive the overlay is invisible to touch (`point(inside:)` false + box-none), so link taps/scrolling are unaffected; during selection JS freezes the snapshot (`onSelectionActive` → freeze/thaw).

Five traps (read before touching this block; every one was hit for real):

1. The effective font size must fold in Dynamic Type everywhere: `fs = fontSize × PixelRatio.getFontScale()` (the code takes
   `useWindowDimensions().fontScale`); wrap cols, rowH, the block-row font and the overlay's CTLine font are all
   derived from this one number, and block rows additionally set `allowFontScaling={false}` against double scaling. RN Text scales by fontScale by default
   while the grid arithmetic does not → on a device with a text size above Large the rendered stack overflows rows×rowH, and the bottom (scale−1)/scale of the screen
   is dead to long-press (a 1.0-scale sim cannot reproduce it; `simctl ui content_size extra-large` can).
2. Do not attach UITextInteraction: its internal gestures clear `selectedTextRange` every frame during a handle drag,
   so the drag breaks (proven in the sim). Band/handles/loupe/menu are implemented explicitly with the three public pieces above; the system handle views also need
   `isUserInteractionEnabled = false`, or the knobs swallow touches and cannot be dragged.
3. Pass colours across interop as hex strings (`"#RRGGBB"` prop, parsed natively): `processColor` packs
   ARGB and the new-architecture interop layer decodes RGBA → the blue selection band turns red.
4. The overlay text must come from the same source as the rendering: `flattenGrid` produces the row stack and the overlay text from one wrap,
   with the invariant overlay rows == stack rows (unit-tested); the padding spaces spliced in for the cursor come from the raw line and never leak into
   Copy. Once the row count drifts, every selection below it is misaligned.
5. Swift only consumes props, never computes: rowHeight/fontSize/padTop/padLeft all come from JS
   (`rowHeightFor`/`PAD` are the only numeric source); deriving row height natively from UIFont metrics would replay the misalignment of the
   UITextView era.

### Top bar

- Back ‹ + status badge + primary/secondary. (Focus on Mac was removed on the phone (#85); the top bar no longer holds that
  button, matching the mockup; focusing the Mac is still available from the menu-bar app.)

### Input history is scoped by "work" (2026-09-06)

Input history is scoped by project (falling back to the tmux session name), with this scope first and a cross-scope "recent" topping it up.

Changed only after measuring on a real device: 35 projects, 8791 prompts, filtered to lengths a phone would type.
96% of distinct entries occur in only one project, and they recur within that project
(`发布` 29 times, all in the same project). Only 4% genuinely cross projects, and they are the handful
(`continue` / `继续` / `ok` / `/compact`) that belong to quick replies rather than history.

So a global list of 30 is mostly other projects' words, and the entry you actually want has been pushed out by irrelevant traffic.
That is what needed fixing; "there are unrelated things in it" was only the symptom.

- The scope key is `project`, falling back to the tmux session name. Both are stable across restarts and both are names you chose,
  whereas a pane id is not (after a tmux restart `%7` goes to another pane). Measured, the fallback covers exactly HQ and the panes not in a
  repo (`vps-audit`, `disk-triage`, `日常更新`): 5 of 18, including the one you type into most.
- Two panes of the same repo share one scope, which is what is wanted: they are the same piece of work.
- This scope first, then topped up with cross-scope "recent". So a brand-new project is never emptier than the old global list,
  and the entry you want is at the top. The top-up doubles as the upgrade migration: the old flat array becomes "recent" unchanged, and the first look after upgrading is the same as before.
- Delete by text, and from both sides. The list is "this scope + top-up" stitched together; the 4th item is a position in the rendering,
  and no position in storage; deleting from the scope alone lets the top-up push it back one row lower, which reads as the delete not working.
  Clear clears everything; clearing only this scope lets the top-up refill it at once, which looks like the button did nothing.
- The rules live in `state/history.ts` (testable); the wiring is `Composer`'s `historyScope`;
  test both: storing correctly but reading with the wrong scope shows you someone else's list.

The history sheet follows the sheet palette (§3): `surface` for the sheet, `raised` for
its rounded list and swipeable rows. Rows have horizontal padding so long, mixed-language
prompts do not touch the list edge. The old `bg` row fill painted a black page-coloured
rectangle inside the sheet in dark mode; keep the swipe-to-delete layer behind the raised row.

### Half-typed words must survive (drafts, 2026-09-06)

Unsent input is stored per server, agent session (when known) and pane, and survives leaving the screen. Drafts used to be the composer's local
state; going back to the radar unmounted the screen, so "go see what the other one is doing, then come back and finish" cost you
that sentence. On a phone this is especially common, because what pulls your eyes away is usually a notification.

- Per server/session/pane, never global. A draft is written for that session; showing it in another pane's input box is
  worse than losing it: this box types straight into a live terminal, and a draft on the wrong line is one Enter away from being sent.
  Every pane sees its own or nothing. Detail and HQ share `draftKeyFor`; changing that identity remounts the composer so mounted text/attachments cannot carry across. The readable pane label is separate from the persistence key.
  Legacy pane-only drafts have no trustworthy server identity and are not automatically imported; they remain subject to the existing expiry/cap. Changing the server address can therefore lose continuity; no address guessing or credential-derived keys.
- Expiry matters more than waiting for its pane to return. tmux pane ids are per-server sequence numbers; after a restart
  `%7` is another pane. So drafts have a TTL (7 days) and a cap (20 panes), trimmed on write.
- Empty input means no draft rather than an empty draft; otherwise blanks crowd real drafts out of the cap.
- Refill never overwrites what is being typed. The read is asynchronous; if you have started typing by the time it lands,
  it stays out; otherwise it would wipe the first few characters you just typed.
- Demo neither reads nor writes (the same rule as input history and quick replies): what is in there is what you typed at a real machine.
- The storage rules live in `state/drafts.ts` (testable), the wiring in `Composer`'s `draftKey`;
  each has its own tests, and the wiring half is the half that actually leaks: storing correctly but never refilling
  loses exactly the same experience.

### Composer (terminal input)

Input has a clear hierarchy, foregrounding agent-management input, with free text as the extension:

- Waiting choices come from `/api/options` and are rendered by `ApprovalCard`, not as fixed Yes/Always/No keys.
  The composer provides control keys, saved quick replies, input history and free text.
- The control-key row: `Tab ↑ ↓ ⏎ ⌫ Ctrl-C Esc` (horizontally scrollable). `↑/↓` navigate, `⏎` submits, `⌫` backspaces,
  so interactive TUI pickers (Claude Code's AskUserQuestion, single/multi-select) can be driven in Chat or Terminal. Such
  rich pickers get no one-tap ApprovalCard (bare digits cannot drive them); the in-conversation live prompt and shared key controller are their fallback reply channel.
  A key briefly gains an in-place check and light selection tick on a local tap, without moving the row. This confirms
  the tap, not remote delivery; the send-failure bar reports a refused send. The same keys work in the HQ console.
  (The `␣` space key was removed 2026-08-08: never useful, a literal space can be typed from the input box; `⌫` sends tmux `BSpace`
  to fix a slip on the agent's input line.)
- Free-text box + send: any text, as the catch-all.
- Input goes through `POST /api/send`. For tmux panes, the owner can use the composer; a guest can use it
  only for panes in the input allowlist. For guests, the server also checks the sharing input switch
  and that the grants are current; these sharing restrictions do not apply to the owner.
  A native session outside tmux shows a read-only notice instead of the composer. Terminal input is already implemented.

### Voice input (proposal, not delivered)

The following describes the proposed dedicated voice UI; the current composer does not provide it.

- The microphone key opens a full-screen listening state: pulsing microphone + waveform + live transcript + cancel / send.
- The transcript goes through the same `POST /api/send` as the composer (same write-permission gate).

---

### Knowledge base: "Recent" is a view

"Recent" and "Topics" look at the same entries: recent = the first few of all entries by time, each of which also lives in its own
topic, and the topic counts add up to the total in the title bar. **No entry floats outside a topic.** The interface never said so, and a reader looking at "396 entries" beside a list of 6 reasonably asked "do these not count towards any topic"
(2026-09-07); a sentence under the section now answers it, the same sentence on Mac and phone.

Along the way, a false statement on the Mac side was fixed: the number beside the section title was the library total, while only 12 entries were listed below it.
A number must describe what it lists; the total is already in the window title.

Topics can expand in place as well as being entered. Both ends use a fold row (`▸`/`▾`); one tap shows the topic's
entries where you are; a glance should not cost a screen change plus losing your place.

One deliberate difference between the two ends here: the Mac lists all of a topic's entries when expanded (the window is large and scrollable, and the Mac
has no separate topic page); the phone lists the 5 most recent + "all N ›", and the full list is inside.
Spreading 179 rows into a modal sheet on a phone only moves the problem.

Backing out of an entry returns you to where you were. Back returns to where you tapped in from (a topic page returns to the topic page, never a blanket jump to the root), and each level remembers its own scroll position and restores it. Previously, tapping the fourth entry of a 164-entry topic and backing out
landed you at the top of a different screen; the list you were reading simply vanished.

### Attachments: the plus route must be short

`+` is a scrollable bottom sheet (Photo Library · Video · Camera · File · Paste), with Photos first: the phone is the Mac's
remote control, and most of what people send in is a screenshot they just took; Camera was first only because it was written down first.
A camera that does not open says why on the composer's error line (access refused, no camera, or another failure) instead of
closing the card on nothing: the picker reports these as a result rather than an error, and reading only the photo once made Camera a silent no-op.

After a choice, the card plays no exit animation. The order cannot change (launching the system picker during a Modal's dismiss animation fails
silently on iOS; "+ → Photos" once did nothing at all for that reason), but the animation standing in the way can go: sliding back takes ~300ms,
during which the input bar fills the screen, and only then does the system picker begin its own slide up. Two full animations to pick one image, with a pointless
trip back to the input bar in the middle (user feedback 2026-09-07). Closing by tapping the backdrop or the back gesture
still slides: there the card's disappearance is the result, and the motion is the feedback.

Video selects one clip per visit. Show the 30 MB limit and potential cloud processing. Stage a removable file with a video icon and skip image markup. Library reads block further picks and sends for photos and videos alike. Ignore results after a draft switch. Upload on Send and include the host path.

Photo Library supports multiple selection. One valid selected photo opens the annotation editor and enters staging only on Done; cancelling adds nothing. Multiple valid photos enter staging together in picker order, without stepping through editors. Tap an individual staged image to annotate it; Done replaces that image in place and Cancel preserves it. Camera and image paste retain their editor-first flow. Choosing or cancelling never uploads or sends.

Photo selection owns the complete native read, including the interval after the system picker disappears. A brief Reading photos label explains why Send and adding attachments are unavailable. Return and captured callbacks obey the same synchronous guard; cancellation, error and completion release it without sending. Successful Send removes only its captured attachment IDs, preserving anything returned later for another explicit Send.

During Send, each 72pt thumbnail owns its upload feedback; there is no separate progress row. Queued files show a clock, preparation and server saving use the shared brand loader and short phase label, and measured transfers show a gently interpolated ring with their actual percentage. File names and phases remain available to accessibility. The ring never advances beyond observed bytes and respects Reduce Motion; unknown totals stay indeterminate. Uploading all bytes means saving, not success; only a valid server response produces a completed check. Both the network response and shared batch uploader reject empty or whitespace-only saved paths, preserving nonblank paths exactly; this checks the response contract, not remote file existence. Waiting thumbnails have no 0% overlays. A failed thumbnail offers explicit Retry sending through the existing guarded message-send action, retaining the caption and all attachments; nothing retries automatically. This is the same Composer in Detail/HQ and phone/iPad layouts; input and target authorization remain unchanged.

Paste also goes into the editor first, but that is unrelated to the interface: the clipboard hands over a data: URI, and the editor is the step that turns it into a file.

What the editor hands over is the picture, not the screen it was edited on (2026-10-05). It used to capture its whole canvas: the picture letterboxed in a
full-screen view, so the upload carried the margins (a phone screenshot filled 41% of its height) at the screen's size, and wide-colour phones wrote it
as a 16-bit PNG. Now marks are drawn on a frame laid out to the picture's own shape, and Done renders that frame again off screen at the picture's own
pixels, whatever their size (no hidden cap: a scaled picture must not be called the original), with the same marks through a viewBox of the fitted
size, then writes an 8-bit JPEG. A mark keeps its place on both axes by one factor; Redact stays opaque. If the device cannot make the full-size export,
the editor says so with the picture's size and offers a 4096 px long edge, which the reader picks or not; it no longer closes on nothing, dropping the
picture and its marks. Coordinates and the offered size live in `src/ui/markupGeometry.ts`.

### Controls floating over terminal content (exit full screen etc.)

A control floating over arbitrary terminal output cannot borrow contrast from its background. The exit-full-screen pill once used a translucent fill
(`rgba(20,20,22,0.82)`) + a 0.14-alpha hairline border; the terminal's own text showed straight through, and the control blurred into the background.
The iron rule: **the fill must be opaque**, the border a real line, plus a drop shadow to lift it. Then the same pill reads on dense text,
on a blank panel, and under dark or light terminal themes. Text uses a fixed light colour (such surfaces are always dark; `pal.fg`
turns near-black in light mode → invisible, see [[mobile-light-mode-dark-surface-trap]]).

The icon expresses the action: exit full screen uses `✕` (close) rather than `⤡` (a diagonal resize arrow reads as
"bigger/smaller"), and is paired with the full word ("Exit full screen") to leave nothing to guess. Superseded on the glyph: §17's full-screen exit control is now four corner marks, and `✕` was rejected there for reading as "close this content"; the opacity rule above still stands.

### Full-screen mode = reading mode

Full screen is defined as maximum reading space: content only (terminal/chat); the top chrome and the bottom
composer/key row are all hidden, and restored on exit (decided by the user 2026-08). ApprovalCard / the send-failure bar are
exception-state reminders rather than chrome, and still surface. In terminal full screen the safe-area backing must use the terminal's own dark
(`TERM_BG` / the terminal theme's background), never the app theme: in light mode `pal.bg` once painted a bright strip above an always-dark terminal
(the backing variant of the dark-surface trap); the chat's full-screen backing still follows the theme (the chat surface itself follows the theme).

Full screen must really be full screen (raised a second time by the user 2026-09-07, 「上沿还是很低，屏效很差」, "the top edge is still very low, poor use of the screen"): in full screen the container
no longer applies the top safe area, and content draws up to the physical top of the screen. The status bar is already hidden there, so that ~59pt
safe area was reserving space for a status bar that did not exist; stacked on the content layer's original 42pt offset, a view meant for "maximum reading space"
had ~100pt of nothing pressing on its top. Both are reclaimed: portrait gains about 12% reading height, landscape (where the reading area
was only ~390pt) gains about a quarter.

The cost, stated plainly: the topmost line goes under the Dynamic Island. Acceptable, because the island covers a scrollable region rather than a
fixed frame: you read the live tail at the bottom, and the older content in the island's band is one flick away. This differs from the 2026-08-09 case:
there the permanently covered first line sat under a full-width pill with text; the exit control is now a 28pt
corner mark occupying one corner, and in landscape the cost drops from "a whole line" to "a small piece of a line". The exit control positions itself by
`useSafeAreaInsets().top`, so it still sits below the island. The full-screen backing is painted edge to edge by the outer container, and the island's band
still uses the terminal's own dark, so no bright strip appears.

In landscape the safe areas are left and right: with `SafeAreaView` taking only `top`, the notch/island moves to the side in landscape and
both terminal and chat slide under it. Take `['top','left','right']`; in portrait the side insets are 0, so this only affects landscape.

In full-screen chat, the fixed Collapse all / Expand all control also uses the raw top safe-area inset and a horizontal gutter. It floats independently of the scrolling content, like the exit control, so its label and touch target clear rounded corners and the Dynamic Island without reserving a full-width empty strip.

### Compact external conversation header

Phone and iPad external readers show one title line and one harness / read-only line.
The title opens a bounded, scrollable details sheet with the full title, source,
original-client input guidance and any recorded launch/current-client evidence.
These explanations do not reserve permanent conversation space or imply control.
Back and session tools keep separate 44pt targets. Navigation labels use the shared
chrome text-size limit; details remain fully scalable. Closing details preserves the
conversation; changing server, home or session, or losing authorization, closes them.

### Desktop follow settings

The paired owner taps a desktop row to open [read-only Chat](desktop-conversation.md).
Its long-press menu opens **Follow settings**. Phone and iPad share `SessionFollowSheet`:
a bottom sheet bounded to 560pt with safe-area padding, scrolling content and **Done**
in the header. Identity and **ChatGPT desktop · This Mac** appear once. All three rows
remain in place: **HQ follow**, **Conversation notifications** and **Save to knowledge base**.
Each has a short explanation and native switch appearance matching other App settings.
The optional switches are disabled until confirmed HQ follow is on. Turning follow off
clears both grants; re-enabling does not restore them. A static note explains this dependency
and retention of existing records. Before the first read, placeholders avoid showing false
default values. A fixed 56pt status area shows loading, updating, updated or error feedback.

Every toggle saves immediately using the last confirmed revision; there is no local draft
or Save/Cancel step. Pending writes block dismissal and duplicate changes. Read-only loading
can be dismissed. After a conflict or missing write receipt, a fresh read reconciles the
actual policy before edits resume; a failed read disables changes and offers Reload.
Permissions are never retried automatically. Only confirmed writes or reconciliation refresh
the list badge. Changing server/conversation unmounts the form so late responses cannot
affect another Mac. Unknown/older core policy fields do not show a working control.
Status-only rows are excluded from managed counters and HQ needs-you. No desktop input
or adoption action is introduced. See [desktop follow design](desktop-follow.md).

## 5. iPad / tablets and adaptive layout (rewritten 2026-09-12)

The iPad is a different shape from the phone: the large canvas takes the whole picture in with "sidebar radar + main area". This section was first written in 2026-07 and half built
(`SplitScreen`, `ui/layout.ts`), then deferred for the first store release; the target was always iPhone-only, so it never reached a device.
The basis for this rewrite: that half implementation was a copy of RadarScreen, and every radar change over two months (the floating HQ disc, the errored section,
the guest banner, the long-press menu) landed only on the phone. Design canvas: the design canvas ;
decision record: the design.md of openspec change `ipad-universal-app` (D1 to D11).

### One rule, two shells

- `regular`: window width ≥ 768 and height ≥ 600 (`isSplitCanvas` in `ui/layout.ts`, unchanged) → sidebar + main area.
- `compact`: everything else → the phone's stacked navigation, unchanged to the letter.
- iPad 1/2 split (683 wide) and Slide Over (320) are compact, deliberately; 2/3 split (910) is regular.
  **A phone in landscape stays compact**: iPhone landscape at 852 to 932 wide and 393 to 430 tall fails the height line, because the regular shell is an iPad layout and a wide phone is still a phone.
- Screens do not read the window size to pick a layout; only the shell does (`useSizeClass()`), and a screen receives a `layout` prop.

### Layout (regular)

- Sidebar: 300pt when ≥ 1000 wide, otherwise 280pt. Its content is the phone's radar: brand + server name + connection dot + one summary line;
  §3's collapsible sections and section dividers; the selected row uses the `rowSelected` ground + a 2.5pt cyan bar on the left; at the bottom the HQ card
  (a persistent sidebar uses a card rather than the floating disc) and the "all panes" entrance.
- The sidebar can be collapsed (top-left button or ⌃⌘S, remembered). The 2026-07 version said "in portrait or a narrowed split the sidebar becomes a ☰ drawer";
  this rewrite rejects it: an 11" portrait is 834 wide, and a 280 sidebar leaves the main area 554, wider than any phone; a drawer is a second layout raised for a problem
  that does not exist in the numbers. "I want the whole width" is served by the collapse button, which also covers 768 to 1000 windows in Stage Manager.
- Main area: shows one of the currently selected things: a pane's Detail, the HQ page, all panes. Tapping any sidebar row switches in place, no page push.
- Reading width: chat, the HQ conversation area and Settings cap at 760pt and centre; the terminal is never capped, more columns being the point of a big screen.
- Form-like sheets (board / usage) keep pageSheet, which iPadOS itself centres as a form sheet;
  the knowledge base in regular is a two-column "list | body" (like the menu-bar window, §4 "The menu bar's knowledge base").
- HQ's background-task row belongs to `HQView`, the page used by both shells. In the regular shell it sits above the HQ composer;
  its task sheet is centred at up to 760pt, and tapping a task selects its pane in the main area. The share-link delivery sheet
  is centred at up to 600pt. Both remain bottom sheets on compact canvases, including narrow iPad multitasking windows.
- Demo tasks use actual sample panes and follow their status changes, so the same task-to-pane path works during the iPad tour without contradicting the radar.
- The initial split-shell selection prefers an ordinary pane. If HQ is the only session, it opens the HQ page; HQ never appears as the default generic terminal detail.

### No copies: the sidebar is the phone's radar

The phone's radar screen and the sidebar render the same `RadarPanel`; the difference is props only: how a row opens (push a route / select in place),
which row is selected, width, and whether the HQ entrance is a card or the disc. Detail was already shared (`DetailView`); the HQ page and all panes split into
"a route shell (compact: back button, safe area) + a view (used by both shells)". `SplitScreen.tsx` is deleted.
One structural test stands guard: a second radar shell, a screen picking its own layout from the window size, or `SplitScreen` coming back turns the build red.

### "What is open" is workspace state

The currently open pane / HQ / all panes sit in one `WorkspaceContext`. The compact shell translates it into navigation,
the regular shell renders it into the main area. Push deep links, the HQ page's "Open session" and keyboard commands only change this state and know nothing about either shell.

### The HQ page (regular)

Columns require at least 800pt in the main area after accounting for the visible sidebar: 440pt for the conversation and 360pt for the inspector (`ui/layout.ts`). A narrower main area uses the same zone tabs as the phone, while retaining the workspace sidebar and regular resource sheets. Rotation and hiding or showing the sidebar reevaluate this rule. The outer iPad size class alone must not force three columns onto a portrait window.

The report header (verdict sentence, standing line, three doors) spans the main area. With enough width, the conversation is on the left (capped at 760pt), and the 360pt inspector on the right shows decisions and running sessions. HQ's recorded actions appear alongside the conversation; the header's action count opens their detailed list. Quick chips and the input box stay below the conversation.
The canvas's second page records the two other directions and their cost: B stacks both sections above the conversation (everything visible at once, but the conversation loses 150pt per screen and the two sections
scroll together); C keeps the phone's tabs, just wider (no new layout to maintain, but a 1194pt screen shows one section, and the things needing your call stay hidden behind a tab).

### iPad extras

- Hardware keyboard: one native bridge (`UIKeyCommand`) + one table (`src/keys/keymap.ts`). ↑↓ move the radar selection, ⏎ opens,
  ⌘1 to ⌘9 jump to row n, ⌘⇧H HQ, ⌘⇧P all panes, ⌘F search panes, ⌘K focus the input box, esc closes a sheet, ⌘[ ⌘] chat/terminal,
  ⌘= ⌘− font size, ⌃⌘S collapse the sidebar. The system's hold-⌘ overlay is generated from the titles. The table is in `src/keys/keymap.ts`, and a test pins that every binding is present.
  The simulator cannot verify dispatch: XCTest's key injection only types, it does not dispatch UIKeyCommand; whether the bridge receives anything can only be checked by pressing a real keyboard once.
- Pointer: rows and buttons tint with `rowSelected` on hover; no custom cursor.
- Multitasking: `UIRequiresFullScreen` is not declared; Split View / Slide Over / Stage Manager are all allowed, and the shell follows the window.
  Multiple windows (scenes) and Apple Pencil markup are out of scope this time.
- Orientation: all four supported; none is locked out.
- Store: the 13" iPad screenshot set (landscape 2752×2064, `frame-shots.mjs --slot ipad`) is drawn by the phone's demo-mode pipeline on an iPad Pro 13"
  simulator, in both languages (`GTMUX_DEBUG_LANG` forces the language); the lock-screen shot exists only for the phone (a Live Activity has no iPad presentation).
- Demo is the same shell: on iPad, demo mode is sidebar + main area, and App Review sees what users see (SURFACES.md §3).

---

## 6. Visual rules recap (consistent with the menu bar)

- Status: waiting `#EF4444` red square·double bar / working `#06B6D4` cyan circle·loading ring (slow rotation, 2s per turn, respecting Reduce Motion; DESIGN §10) /
  idle `#22C55E` green circle·check / running `#8E8E93` grey circle·dot.
- Activity groups: needs-you → errored (when present) → working → idle, including neutral `running` agents. Neutral rows retain their grey dot and original timestamps; grouping never asserts completion. The waiting title is red, errors amber, the rest neutral.
- Dark/light (theme.ts): dark `bg #0D0D0F · surface #1C1C1F`; light `bg #F2F2F7 · surface #FFF`.
- i18n: en/zh follows the system, lockable in Settings; CJK truncates with an ellipsis, never wraps.
- Motion: only the single idle→waiting pulse; everything else quiet. No gratuitous gradients, no glowing shadows, no marketing copy.
- English capitalisation has exactly three registers, decided by "what this text is doing" (settled 2026-09-05; before that
  the three tabs were `your call` / `what HQ did` / `console`, with `Situation board`
  and `Activity` on the same screen, and the user's verdict was 「大小写感觉很随意不专业」, "the capitalisation feels arbitrary and unprofessional"):
  1. Sentence case for every "name" and "action": section/tab titles, buttons,
     chips, sheet titles, settings rows, group titles. `Your call` / `HQ's work` / `Console` /
     `Mark it landed…` / `Open session`. Proper nouns keep their form (`HQ` / `gtmux` / `Tab`).
     Capitalise the first word only: Title Case demands a per-word "is this important" call, which is exactly where arbitrariness comes from.
  2. All lowercase for the status words themselves: `waiting` / `working` / `idle` / `running` / `errored` /
     `offline` / `reconnecting…` / `read-only` / `landed`. This is the status language shared by three surfaces;
     a status is a state, and capitalising it promotes it to a title.
  3. Small all-caps (eyebrow) for the key beside a value: `FLEET` / `USAGE` / `BOARD` /
     `WAITING ON YOU` / `NEEDS YOU`. Generated by the `textTransform` style; the source is written lowercase
     (the menu bar likewise, `.uppercased()`), so it is always a visual tier and never a spelling choice.
  Chinese has no case, but one group of labels must share a part of speech: three tabs are either all noun phrases or all
  questions, never a mix of 「该你拍板 / 参谋长做了什么 / 对话」 (your call / what the chief of staff did / conversation). Menu-bar DESIGN §17 is the same rule.

---

## 7. Push and connectivity

- Path: `gtmux serve → push relay (holds the APNs key, stateless) → APNs → device`. iOS uses native
  APNs tokens, no Firebase needed; the token is stored on the Mac via `POST /api/push/register`.
- Two kinds of `alert`: `waiting` (any state→waiting) / `done` (working→idle). In the foreground these become in-app banners.
- The Servers list has an owner-only switch for notifications from each paired Mac. It is independent of the currently open Mac. Existing pairings default on; re-pairing preserves a muted source. The global switch and alert-kind switches in Settings apply across all selected Macs. A disabled source is unregistered from that Mac, including silent badge pushes. The Live Activity follows the same switches (2026-10-03; it used to be left running, which put a card on the lock screen for a Mac the user had just silenced): while the open Mac may not notify, no card is started or updated and no activity token is registered; turning it off asks the Mac to drop the token (the Mac pushes the card an `end`) and ends the card on the phone even if the Mac is unreachable. Turning off a single alert kind leaves the card alone. Sync retries on foreground and through reported alternate addresses. If a Mac is unreachable, the row says pending sync and warns it may still notify; it offers Retry rather than implying the remote token was removed. Guest links have no source switch. Notification quick replies route by a uniquely matched Mac name; ambiguous names never send input to the open Mac.
- Tapping a push deep-links to that pane's Detail (reading `pane` from the payload).
- Push receipt uses Apple's APNs path. Pane reads, terminal input, focus and notification quick replies
  require a reachable Mac address, via LAN, tunnel or VPN; receipt of a push does not establish that connection.
- **Connection settings (2026-10-01, `mobile-connection-settings`).** The group heading names the Mac; Status shows connectivity, Route shows the current or last reported place, and Sharing & pairing opens share links and paired devices. Switch Mac stays in its own group. Owners always see Route: loading, a failed read, zero choices or one choice must not hide a setting. Guests never see this owner control; their Status row still names the destination. Offline, Route names the last known place and explains that connection is required. A failed refresh preserves known choices and offers retry on the route page; it is never described as one available route. An empty successful response explains that the Mac reports no Direct routes. Choices appear before latency probes finish, with each result filled in independently. Older reads and probes cannot overwrite a newer request, another Mac or an accepted move. Settings reloads on focus and reconnection. Only reachable alternatives can be selected; offline or failed reads disable moving. Latency is measured from the current device, with a measurement time.
- **What each Mac is (2026-10-06, server-host-details; the user asked to see each server's real host name and OS).** An owned Mac that answers its probe is asked `GET /api/host`; the answer is kept five minutes per credential (URL and token, never the URL alone, so a share link for the same address is never shown an owner's answer) and checked every minute while the page is shown, so it is asked again once stale. The list subtitle contains connection and notification-sync state only; host identity belongs in Details, avoiding a second name and truncated metadata. A late host response does not alter list content or height. ••• gains **Details**, a sheet titled by the name the user gave the Mac, with its state and system under the title ("Connected · macOS 26.1") and Done beside it, then three groups: On this phone (the address, with a copy button, and the access), This Mac (computer name, host name, system with build, chip and architecture, cores, memory, up for), and gtmux (version, serve running for, tmux). An empty field is left out. **Its layout (2026-10-07, from the user's markup):** each group is an inset card one step above the sheet (`raised`, as RowSheet's controls are), not a band from edge to edge; a label never gives up its width to a value, as it did when a long chip string squeezed "Chip" to one letter a line; every fact places its label above a selectable, wrapping value, so long names and systems use the same reading order; values are body-coloured and labels secondary, where values used to be the faint `fg3` a settings row uses. The chip drops Intel's "(R)", "(TM)" and "CPU". There is no Name row, because the title is the name. Like every bottom sheet (SheetShell), it is never taller than the window less the top safe area and a 24pt gap, so in landscape it scrolls instead of rising past the top of the screen (F14), and nothing around its content takes the touch, so a scroll inside it can be dragged (F15: a do-nothing Pressable around every sheet stopped the details from scrolling in either orientation). The sheet asks the Mac afresh; an unreachable Mac still shows the first group and says it could not be reached; an older gtmux (404) says it is too old; a rejected credential (401) says to pair again, and that Mac's status line reads red "Access rejected" instead of "Available" (the probe only says it answers; the 401 says it will not take this phone); a share link is never asked and says it does not include these details. "Cores" is shown as logical CPUs: the serve reports the CPUs its process may use and the architecture gtmux runs as, not a separate hardware probe.
- **Server list: two layers, two lines per Mac (2026-10-05, servers-reachability; it was one line per Mac from 2026-10-03).** Each row says two things, each with its own mark. **Which Mac is open:** a check before its name, as in the iOS Wi-Fi list, on that row only. **Whether each Mac answers:** a status line under every name. On the open Mac it is the live link: a filled dot, green Connected, amber Connecting, red Access rejected or Can't reach. On every other Mac it is what a probe found: a hollow dot, green Available, red Can't reach, grey Checking…. The probe is the unauthenticated `GET /api/health`, sent while the page is shown: on arrival, then every 15s. "Available" claims only that the Mac answers, not that it will take this phone. Every row is exactly two lines high whatever its state. A pending notification setting is a clause on the status line ("Can't reach · notifications start when it answers"), and a sync in flight is not shown. The page used to jump on every tap: each change set every Mac "syncing", and each row grew an "Updating…" line and shrank again. There is no Retry sync: a Mac whose setting is pending gets it again the moment a probe finds it answering. The rest of this entry still holds, from 2026-10-03: Each group (My Macs, Shared with me) is one inset card of rows, Wi-Fi style: the name, a bell, and •••. Tapping the row connects; the bell and ••• are separate, accessible targets (the bell is a switch to VoiceOver: "<Mac> · Notifications", on/off). The bell is the stored per-Mac choice: brand-tinted when on, struck through and grey when muted. The address moved into the ••• menu, under the name; a card per Mac with name, address, status and a Notifications row was four lines to say what one says. (Until 2026-10-05 a second line appeared only when something needed reading, with a separate Retry sync; both are replaced by the status line above.) The global pause ("paused in Settings") is said once, under the My Macs card, not on every row. The selected Mac is green only when connected, and its server-mode ring is scoped to that Mac. More options holds Rename and removal (removal still requires confirmation); a reversible Disconnect action is neutral. **More options is a menu that drops from ••• (2026-10-07; it was a system alert that stacked five equal buttons mid-screen, the destructive one among the neutral ones, with Cancel on a row of its own).** Its header is the name, then the Mac's own name while a rename is in effect, then the address by host, without `https://`. Below that come three groups: Details and Rename; Disconnect, only on the open Mac; and Remove this server…, last and in red, which still asks first. Tapping outside closes it, so it has no Cancel. It opens under ••• and right-aligned with it, or above when there is no room below. It stays hidden until ••• has been measured, so it never appears in one place and jumps to another; if no measurement arrives within 150ms, it shows at the window's top right. While it is open, ••• stays lit on a circle above the dim, so it is clear what the menu hangs from. Its items are buttons to VoiceOver: "menuitem" maps to no trait on the new architecture, so an item read as plain text. An item runs once the menu has gone, because iOS will not present the next alert or sheet while the menu is still dismissing. Guest rows omit the bell. ContentColumn supplies the same bounded layout on phone and iPad.
- **The order is the reader's (2026-10-05).** Hold a row and drag it: the row lifts, the page stops scrolling, the rows between step aside to show where it will land (they trade places at half a row), and the page scrolls by itself while the finger is near its top or bottom edge. Letting go saves; a gesture the system takes away, or a hold let go in place, changes nothing. Each section is ordered on its own (My Macs, Shared with me). VoiceOver gets Move up / Move down on each row and hears the new place. A tap still connects, and a drag never taps; the bell and ••• keep their own presses. The order is the saved list's own order, on this phone, by url: a new Mac goes at the end, a re-pair or an address change keeps its place (both used to move it to the front), and removing one leaves the rest as they were. It is written before it is shown, so an order that did not save goes back and says so. No gesture library: `PanResponder` + `Animated`, as HQDisc (`src/ui/ReorderableList.tsx`).
- **Rename is the phone's, not the Mac's.** A Mac's name is its macOS ComputerName ("MBP-C35NXHDQDG-2300"), which gtmux has no business changing. Rename (in •••, a native text prompt prefilled with the current name) stores a name on the phone, shown everywhere the app names that Mac. The Mac's own name stays beside it, because pushes carry it: notification routing and quick replies keep matching on it, and the banner's subtitle still shows it, since the notification extension cannot read the app's storage. The prompt says so rather than letting it surprise anyone. An empty name restores the Mac's own; re-pairing keeps the phone's name. While a rename is in effect, ••• shows the Mac's own name above the address.
- **Never "this Mac" on a phone.** It points at a machine that is not in the room, and says nothing at all when several are paired. Every sentence names the Mac ("Routes MacBook Pro can use", "Every device on MacBook Pro moves with it"), falling back to "your Mac" when it has no name. The menu bar, where the user is sitting at the machine, says "here" instead (本机).
- **The connection line says WHERE it goes (2026-09-23, `direct-server-choice`).** Settings' Connection
  row used to read "Connected · tunnel.example.dev/p35047". A host name is not a place, and once Direct
  became a pool the question a user away from their Mac has is which one they are going through. So the
  row reads "Connected · Shanghai", in the reader's language, and keeps the address only where there is
  no place to name: a local address, the standard tunnel. Offline it still says where it was last
  reached. A paired owner can always open the Route page while connected;
  it names the current route above the list and marks its row "In use" with a check. An
  accepted move marks the destination immediately while the Mac reconnects. A guest cannot
  see this control, and a phone that cannot reach the Mac cannot ask it to move.
- **A Mac may answer at more than one address (2026-09-23, `direct-server-choice`).** Direct is a pool of
  servers, and a Mac can move between them: its account and its port stay, only the host name changes. So
  the app asks a Mac, on every connection, where else it answers (`GET /api/addresses`) and keeps the list
  with that pairing. When the saved address stops answering, the reconnect that is already running also
  tries the others, and the first that takes the token becomes the address from then on. **No new screen,
  and nothing for the user to do**: a move looks like the reconnect the app already shows. The only place a
  user meets it is when NOTHING answers — then it is the plain "can't reach this Mac" it has always been,
  and the fix is to scan the pairing code again, which is exactly the case of a device that paired and never
  connected before the move.
### Usage widgets

On iOS/iPadOS 17+, the existing extension also offers configurable small, medium and large
Home Screen usage widgets and circular/rectangular/inline Lock Screen families.
Medium and large summarize up to three and six agents respectively, or compare two
pinned agents. The footer counts omitted limits and flags those already full.
They show provider capacity or locally recorded daily/seven-day output when capacity
is unavailable, with source and reading time. Output is not billing or remaining
quota; a cached day keeps its date after midnight. Expired data never implies
zero usage or a replenished allowance. The parent refreshes through the selected
owner's existing private pairing; the extension reads only a bounded, credential-free
App Group snapshot. Tapping opens Usage even without HQ. See [usage widgets](../widgets.md)
for freshness, system scheduling, shared macOS views and signing prerequisites.

### The lock-screen card and Dynamic Island (Live Activity) · redone 2026-09-10

It answers exactly one question: is anything waiting on me, which one, what did it ask, and for how long. The card's top line used to be
"2 waiting · 3 working", a number, which cannot answer the last three; and the answers (the session name +
the agent's own words) were in the pushed data all along, surfacing only in the fallback branch for "no session can be listed at all".

- The main column goes to the one waiting on you: the session name at 16pt bold, its question on one line, and the waiting time via `.timer`,
  ticking locally (no push budget spent). When nobody is waiting it becomes "N running / longest for", and when all is idle one line, "All quiet".
- The card's ground follows the state (a very faint red / cyan / green / grey gradient). It is a backing only;
  the state is still carried by the status mark with DESIGN §1's colour + shape + glyph.
- **The height budget is 160pt, and it is hard.** The implementation measures about 136pt. The first draft of this version ran to 206pt, which a device
  simply clips. Every line added here must be taken from somewhere else, so the question gets one line, only two sessions are listed below it,
  and "and N more" goes to the count strip at the top rather than another line.
- The server name is the card's identity. gtmux connects to several Macs and switches between them (`App.tsx` keys on
  the Mac's url, and a switch remounts the whole thing: end the old card, open a new one under the new name). Two Macs are two cards that look
  much alike, so the name walks the first line with the status dot instead of shrinking into small grey text.
- On disconnect everything drops to grey, the timer changes from counting up to "how long ago", and a sentence says why it stopped.
  A red card still counting upward says the opposite of the facts.
- Dynamic Island, compact: the status mark on the left; on the right, when someone is waiting, the waiting time (the mark on the left already says
  how many, and "waiting four minutes" is the number that decides whether to take the phone out), otherwise back to the count.
- The loading ring does not rotate, and that is deliberate. Measured on a device 2026-08-13: `.repeatForever` rotation
  simply does not run in a Live Activity; WidgetKit renders timeline snapshots only. The motion comes from those locally ticking timers.

- The card speaks Chinese too (2026-09-11). The card had not one word of Chinese: the whole app is bilingual except the lock screen,
  which is precisely the side users see without opening the app. The widget extension cannot read the app's `GTMUX_LANG`;
  it follows the system language (`Locale.preferredLanguages`), which for a lock screen is how it should be anyway.

### The store's lock-screen screenshot is drawn from source

The store lock-screen image is drawn by `mobileapp/scripts/render-lockscreen.mjs` with synthetic session names.
It is a visual illustration, not a capture of a delivered APNs notification or a running Live Activity.
The original capture environment could not supply this image; that observation is not a claim about every simulator build.

`widget-tokens.mjs` reads 17 values and checks the order of four widget bands in
`ios/GtmuxWidget/GtmuxWidget.swift`. Other layout, text and visual details remain in the drawing code.
**When the widget changes, compare and update the drawing too**: passing the token check does not prove that the
whole image matches. See [the capture procedure](../appstore-shots.md).

### Why the card was "late" (fixed 2026-09-10)

The Mac re-sends the card's state at the moments a card is likely stale: when a token registers, when the phone reconnects, and on a 5-minute heartbeat; a token APNs reports dead is forgotten.

The 2026-09-10 investigation recorded a Mac recomputing every 1.5 seconds, pushing on changes
(about once a minute in that fleet), and relay requests acknowledged by APNs, with
`NSSupportsLiveActivitiesFrequentUpdates` on and priority 10. This is the historical observation behind these fixes:

- Push the current state the moment a token registers. A freshly created card (app restart, phone restart, switching to this Mac) used to
  wait for the fleet's next change.
- Push once more when the phone reconnects. It has just come back, and the card most likely shows the version from before it left.
- Push failures are no longer swallowed. When APNs says 410 (dead token), forget it: switching a phone between two Macs leaves exactly this kind of dead token,
  and the Mac switched away from would push at a non-existent card forever; other failures are counted so doctor can see them.
- The fallback heartbeat changed from 30 minutes to 5 minutes. A running server can try the current state again
  without another tally change. Failed delivery can still leave the card stale beyond five minutes; this is a send cadence, not a delivery deadline.

- Current pairing QR v2: `{ "v":2, "url":"https://host:port", "enrollCode":"<one-time-code>" }`.
  The app exchanges the code for a device token; the CLI omits `name` and the app derives a label from the URL.
  `name` is optional in v2: the menu-bar app includes the Mac's name in its QR.
  Legacy v1 remains accepted: `{ "v":1, "url":"https://host:port", "token":"<serve-token>", "name":"…" }`.
  The tunnel pairing block falls back to v1 when it cannot mint a code, so that QR contains the owner token itself.

---

## 8. States and edges

| Scenario | Behaviour |
|---|---|
| 0 agents | empty-state card "no coding agent running", no error |
| stale guest grants | guest banner and empty radar explain that access expired and the owner must re-grant; keep the connection and clear the notice after a refreshed capability confirms recovery |
| 1 waiting | lands in "needs you": red square·double bar + faint red ground + one pulse |
| 15+ | the list scrolls; the "waiting only" filter narrows it |
| very long task / CJK | single-line ellipsis truncation, never wraps/overflows |
| offline / reconnecting | offline red dot / reconnecting; pushes still arrive via APNs |
| idle→waiting | green circle→red square, one pulse + alert |

---

## 8b. The What's New popup

Shown once after an update, the equivalent of the CLI's `gtmux whatsnew`; viewable again any time under Settings → About
(release notes you can only read once are notes you cannot read).

Spanning versions is the core scenario: a user who skipped three versions must see all three versions' notes.

- Older versions fold (whatsnew-fold-older, 2026-09-14: 「whats new 会越来越多，比较旧版本的信息应该默认折叠」). The newest version is open; every older one is a heading with its item count and a chevron, and opens in place, Settings included. This replaces the eight-item cap below: a reader who skipped versions still sees that they exist and how much each changed, and the card stays one screen however long the archive grows. The cap's three rules are kept for the record.
- Headings and items are laid out as written (2026-09-15). The store notes since 1.0.17 are headings with `- ` items under them; the popup drew every line as a bullet, so each item showed as "• - The same app…". `state/whatsnew.noteItems` reads the structure: a heading carries no bullet, an item is indented under it, and a release without `- ` lines stays a flat list.
- Two tiers, isomorphic with the CLI (superseded by the fold above; kept for the record):
  - The popup = a summary. Grouped by version, newest first, truncated to 8 items (the CLI's `changelogMax` is 5; here it is
    a card the user is actively reading, and 8 lets a common single-version release (5 to 6 items) show in full, with folding appearing only when "you really did
    skip versions"). The fold shows `N more — show all` and expands in place, no page change.
  - Settings → What's New = the full set, expanded.
- Three rules for truncation (all in the spec): a version shows in full or folds in full ("3 of 0.46.0's 6 items"
  means nothing to a reader); the fold is always a suffix (skipping a middle version to fit a smaller one
  tells the reader that version changed nothing); the newest version always shows, even if it alone exceeds the cap.
- The copy comes from the per-version archive `mobileapp/release-notes/<version>.{en,zh}.txt`, compiled by
  `scripts/gen-release-notes.sh` into `src/releaseNotes.ts` (newest first). **App Store metadata cannot be the source**:
  it is overwritten every release, leaving only the current version. `set-version.sh` archives the current store copy under the new version number when
  the copy actually changed, so the normal release flow needs no extra step. `check-design.sh` regenerates and compares byte for byte; a mismatch is red.
- Language follows the three-state language setting (system / EN / Chinese); a missing language falls back to the other, the same fallback rule as the CLI's
  `user:` / `user-zh:` blocks in a tag. The truncation count is taken in the language being read.
- Versions are ordered by numeric segments (0.10 after 0.9); archive entries newer than the binary are not shown.
- No popup on first install: with no old version seen, nothing is "new". Record the version silently and let the first update be the first greeting.
  Versions with no archive content likewise do not pop (a CLI-only release may genuinely have nothing to say to phone users).
- Visuals (§6 iron rules): no NEW/ENHANCED/FIXED columns, no emphasis fills, no motion; release notes are
  read once and closed, and dressing them up is the forbidden marketing register. A centred card rather than a full-screen page; the backdrop or the button both close it. Items
  are prose and wrap rather than ellipsise (§8's CJK ellipsis rule is for list rows).
- Brand comes from the product's own vocabulary: the card header holds `BrandMark` (the app icon's pane grid),
  version numbers are always `Menlo` (the same monospace as the terminal, branch chips and HQ figures; a version is a token, and tokens are set in monospace),
  and the bullet is a pane cell (a 5pt rounded square) rather than a typographic dot. Nothing more.
- The version number does not appear twice: when group headings are present, the header's version chip yields; with a single version, the reverse. Printing both only adds noise.
- **Never wrap a `ScrollView` in a `Pressable`.** The backdrop was once the card's parent (outer tap closes +
  an inner empty `onPress` blocks pass-through), so a touch was claimed by the JS responder at start and native scrolling never got the gesture;
  the card would not scroll / stuttered (user feedback 2026-08-09). The correct structure: the backdrop is the card's sibling (`absoluteFill`
  behind it), and the card is a plain `View`. A test asserts directly that no `ScrollView` in the component tree has a `Pressable` ancestor.

---

## 9. Roadmap

- Delivered: monitoring, focus, push and terminal input through `POST /api/send`, subject to server permissions.
  Read-only MVP and input Phase 2 are the original rollout stages, not remaining work.
- Android phones and tablets share the React Native interface. See [Android support and delivery](../../mobileapp/ANDROID.md) for platform-specific behavior.
- The dedicated voice interface and HarmonyOS (RNOH) remain proposals.


---

## The HQ command page (HQScreen) · §17

Tapping a `role:"supervisor"` row lands on the dedicated HQScreen instead of an ordinary Detail.

**Iron rule: the HQ page never lists the fleet row by row.** That list belongs to the radar, one step back; the old "fleet situation board"
merely shrank it into the space above the chat, so its answer to "I am redundant" became a fold toggle that, folded, left an empty bar
(`hq-command-page` fixes exactly this). The fleet count stays in the status strip; the list belongs to the radar.

The page answers only the three questions the radar cannot, built from what only the chief of staff knows:

1. The permanent header is two lines: `‹ gtmux HQ ● ` + one verdict sentence (turning amber when someone is waiting on you). That is all.
   This was once four bands (status strip + fleet count/subscription % + verdict + a board row), about 200pt by the stylesheet, about
   260pt with the safe area; with the keyboard up, the conversation below had four or five lines left, and most of those 200pt bought the fleet count and
   disk/memory, one swipe away on the radar. The most expensive pixels cannot be sold to what is visible one step back.
   - The verdict sentence expands (`▸`), and the expansion holds the chief of staff's own latest brief (the newest `⟣` reply in the transcript,
     marker stripped); it already has a 10-minute cadence brief, and its own words beat a count gtmux recomputes. With no brief
     this block does not appear; nothing is invented. The expansion also holds the fleet row, the resource row and the board entrance (nothing that exists today is lost; it just no longer charges permanent rent).
   - Resources rise to permanent only at the red tier (`verdict` already has a `resource` state). Its standing line uses the same red as the HQ resource badge; a lower-tier amber warning stays in the usage/context view. The old version printed disk/memory unconditionally,
     so it read as noise; a line that is always there says nothing when it really should speak.
   - `⟣` belongs to the chief of staff alone; the verdict sentence does not wear it. The verdict is computed by gtmux itself (`hqZones.verdictSentence`),
     and it used to print `⟣` as well, so one mark labelled two voices one line apart: the passage the chief of staff actually wrote, inside the expansion,
     read like a continuation of the line above. The register mark is the only sign of "who is speaking" and cannot be lent out.
   - The verdict sentence and what it expands into must be one object (2026-09-05: 「这一条让人感知能点击的感觉太弱了」, "this row barely feels tappable").
     Before, it was a sentence between two hairlines with a 12pt triangle in the dimmest grey at the right end: that is a status band,
     and readers read it as one. Now the verdict + its expansion form one rounded surface card, the verdict as the card head,
     the arrow the same `›` the whole app uses (rotated 90°), its weight following the sentence it belongs to rather than "the faintest grey available".
     A disclosure control that does not look like the thing it opens gets read as a line of explanation.
   - The quote is the chief of staff's latest sentence, and nothing is quoted when that sentence is routine bookkeeping
     (2026-09-05). Measured over one whole session: `▪ noted:` 41, `✅` 7, `⚠` 2, `◈ 简报` (brief) 1,
     so "take the latest `⟣` reply" printed bookkeeping like "…watermark at 32134" in the header four times out of five, signed as
     a "brief". But skipping back past the bookkeeping to find something "interesting" is worse: that `▪` is often exactly the thing that withdraws
     the alert above it (real case: `⚠ 可能要重开` (may need a restart), three minutes later `▪ noted: 压缩成了…上一条升级撤回` (compaction succeeded… previous escalation withdrawn)),
     and a header that skips it keeps an hours-old, already-void alert hanging under an "all clear" verdict.
     The level comes from the chief of staff's own register marks
     (`⚠` escalation / `✅` done / `◈` brief may stand; `▪` ledger and `📓` distillation may not),
     and the byline states the level (`⟣ 参谋长 · 升级 · 3h前`, chief of staff · escalation · 3h ago); the reader must know which kind they are reading.
   - A brief needs a source and a time, and only a glance's worth (byline + body capped at 3 lines + at most 3 `· ` items).
     A passage with no byline and no time is just a passage; and the full text is already in the conversation below, so printing it again in the header
     puts the same words on one screen twice. The time is the turn's timestamp; if unavailable, none is shown, never an invented one.
     The leading `简报 14:30 │` of a brief is stripped; the byline already says who and how long ago.
   - The chief of staff writes markdown; the header either renders it or strips it, never prints the markup itself (``` `%19` ``` was once shown
     with its backticks). Paired backticks render as monospace; a lone one stays as is, since guessing where it ends would silently restyle the rest of the sentence. A run of backticks closes only on a run of the same length, as CommonMark says, so ``` ``a `b` `` ``` is one span holding a backtick (2026-10-07: pairing single backticks set most of a knowledge entry's paragraph in monospace).
   - Everything in the expansion is a row of one table: a key column, a value column, five rows straight down (2026-09-05:
     「展开后的信息呈现太乱了」, "the expanded information is too messy"). Before, three layouts were stacked: a quotation, a key-value table,
     two "icon + text + arrow" rows, each with its own left edge. Now the board and the knowledge base are rows 4 and 5 of that table
     (keys `BOARD` / `KNOWLEDGE`, a `›` at the right meaning you can go in), and the two decorative icons `▤` / `◆` are gone;
     when a row's key already says board, it does not need a drawing of a board. Values no longer repeat the key either
     (`situation board · 1m ago` → `updated 1m ago`).
     The key column's width is a measured value per language (en 80 / zh 48); five rows sharing one width is what makes it a table.
   - The usage door leads with tokens by day (usage-door-tokens, 2026-09-14: 「展示 usage 的地方都需要类似迭代」): `today 2.8M · 7d 16.2M`, one fact per line of the tile (`HQHeader.destLines`: a phone tile is ~90pt of text, and on one line the second fact always ended as `w…`, 2026-09-14), so every surface that says "usage" answers the same question first. The tightest window lives in the sheet behind the door, drawn with its reset time; an older serve with no `history` shows the windows alone on the tile. The Mac card's usage row has the width and keeps the window after the tokens.
   - The usage row compresses to "one window per plan" (2026-09-06).
     Once Codex quotas came in, the window count doubled and the row began truncating in the middle of a number (`Fable 11…`);
     a percentage is the last thing that may be truncated. Now each plan keeps only its tightest window,
     labelled with whose it is (`claude wk 18% · codex wk 1%`). The tightest, because this row answers
     "where am I standing right now"; deliberately unlike the alert rule (alerts ignore the 5-hour window, since interrupting you for a window that resets
     itself is noise, but when it is the tightest, showing it is the answer).
     An old serve sends no `agent` field; then windows group by their labels and the row falls back to its old form.
   - The expansion is a chief of staff's report (redone 2026-09-06). Measured by the page's own criterion,
     "what only the chief of staff knows", three of the old six rows fail: `FLEET 0 需要你 · 0 运行 ·
     17 空闲` (0 need you · 0 running · 17 idle) is the radar's arithmetic, printed word for word in the radar's top bar; `USAGE` and `MACHINE` are
     sensor readings, all in the usage view. The iron rule says the fleet list belongs to the radar and the count to the status strip, and the count had crawled back
     onto the most expensive pixels of this card. Worse, the order was inverted: the largest and blackest was "all clear", zero information when true,
     and true most of the time; the smallest, faintest and last was "8 waiting for you to take",
     a debt with a clock that only you can repay; and the loudest colour on the card (amber) went to a disk alert you cannot act on from a phone at all.
   - So the expansion gives three rows in the order of a chief of staff's report, each key being the question it answers:
     - Owed (owed): the debt only you can settle (knowledge-base entries waiting to be taken, with the oldest age). It leads,
       because it is the only row on the card that is "actionable and nobody else can do it". **Only it may turn amber**, and only past
       `gtmux doctor`'s line (about two weeks); work in the queue is normal.
       "An agent is waiting on you" is not merged in: the verdict already said so in the attention colour, one line up.
     - Did (did): what the chief of staff did in the last day, taken from the same tally as the "HQ's work" section, so the two cannot disagree.
       This row is the piece the old version lacked entirely, and the reason it read like a dashboard (the week's figures are under "HQ's work" below).
     - Context (context): fleet + usage + machine pressed into one row, shown only when things are out of the ordinary:
       counts only when someone is waiting or running (with all idle, those three numbers repeat the verdict above), usage only for the tightest
       window, the machine only when the core has actually alerted. It is the least urgent row, so it is the only one
       allowed to wrap to two lines; a truncated reading is worse than a wrapped one.
   - A row with nothing to say is absent entirely, never `— `. When the red-tier machine rises to permanent, it is not repeated below
     (the same number in two places reads as two things).
   - The three registers (quotation · figures · document doors) are separated by hairlines rather than spacing.
   - The placement rules live in `hqHeaderModel.ts` (testable); the view `HQHeader.tsx` only draws;
     each has tests (`hqHeaderModel.test.ts` pins the rules, `HQHeader.test.tsx` pins the dividers).
2. Three sections (segmented switch, each filling the whole body, never squeezed onto one screen; in the regular shell the conversation is permanent and the other two sit in the right-hand inspector, §5). The three labels are three peer noun phrases
   (`Your call` / `HQ's work` / `Console` · `该你拍板` / `参谋长动作` / `对话`); a label names a place, so mixing a noun, a question and a noun breaks the set (§6 case rules).
   - Your call: one decision card per `waiting` session: status square · window number · session name · agent · waiting time,
     the ask as the card body, with two actions below: `Open session` · `Ask the chief of staff`. Selecting one makes it the chips' target.
     Empty state: "Nothing needs your call right now."
   - (Retired as a zone, 2026-09-15, hq-work direction A.) The acts below now sit in the Console as small rows between the bubbles, each above the first turn that came after it (`ui/consoleActs.placeActs`), three or more same-verb acts in an hour folded to one row; the header's "HQ did" row keeps the tally and, since 2026-10-05, opens a sheet listing the acts (`HQActsSheet`: the purpose sentence, the last 24 hours' tally, the acts by day in bursts, each leading where it acted). It led to the console until then, which was usually the tab already open, so the tap only selected it again and the commander saw nothing happen (reproduced by %6). A further guess, that a Codex HQ's console shows no acts, was not reproduced: a fake Codex HQ with no transcript still shows them at the end; the tab row is two tabs. The commander's reading (「用途价值不明」) and the analysis are in `docs/design/mockup/hq-work/`: the tab said in a fourth place what HQ's words, the header row and the Mac card already said, with nothing to act on, and an audit is read beside the claim it checks. The paragraph is kept for the record.
   - HQ's work: the chief of staff's own actions (`gtmux:audit:*`): dispatch / reap / bookkeeping / self-check /
     rotation / handover / alerts, each with its object, content and outcome, under a weekly tally. The fleet lifecycle ledger demotes to
     a filter beside it (`参谋长 | 舰队`, chief of staff | fleet).
     Why this is the focus of this version: measured over a week, the chief of staff dispatched 27 times, reaped 4, kept 168 ledger entries, self-checked 8 times,
     and none of it was visible in any interface, while this section was showing "who started, who finished". That gap is what made the page read as a dashboard: a chief of staff that acts for you has to show what it did.
     - An act reads as a sentence and leads somewhere (hq-acts-readable, 2026-09-14: 「不太 get 到要如何理解、利用这些信息，而且这些信息只展示两天的历史」). The rows were the journal's own verbs (`hit pitfalls/… ×2`, `supersede a → b`), pointing at nothing, under no sentence saying what the section is for; and the feed read 24 hours while the tally said "this week". Now: one sentence above the tally says what this is (what HQ did on your behalf, to be checked, nothing to handle); each knowledge act is worded (记下一条 / 改写 / 又踩到 / 晋升给 / 落地 / 不再适用…) and opens the entry; a dispatch or reap opens the session; outcomes are words (已送达 / 被草稿挡住); the core's acts-only read looks back seven days so the week is a week. Rules in `hqActsModel.ts` (`knowledgeAct`, `outcomeWord`, `purposeLine`).
     - Wake deliveries do not count as actions: that is gtmux knocking on its door (1532 a week vs 39 actions), and counting them buries the actions.
       Channel failures stay visible, as the `wake-degraded` alert, which is the part worth hearing.
     - The tally order is fixed: ordering by frequency would put the ledger (168) above dispatch (27), which matters more, and rows that reorder whenever
       a number changes must be re-read every time. Alerts first.
     - Unknown action types still get plain words (last segment, hyphens opened), never `gtmux:audit:xxx` on the face of the page.
     - The timeline needs rhythm: in a column of evenly spaced rows, six quiet hours and a two-minute interval look identical
       (measured feedback 2026-09-10). Scaling the spacing is wrong: six hours would take half a screen, and the same feedback
       asked for a compact screen. So the gap is stated instead of drawn: actions close together collapse into a cluster (threshold 20
       minutes), and between clusters sits one row, "6 h 11 min". A gap takes a row only when there is one; the reader gets the number instead of estimating
       distance. A thin rail on the left strings the entries of a cluster together and breaks at a gap, so the break itself shows the pause.
     - Details can expand, but the entrance appears only when really truncated: an "expand" with nothing more behind it is worse than no entrance. So
       the row text measured via `onTextLayout` is compared with the original, and only a shortfall counts as truncated (`detailTruncated`); when the platform gives
       no per-line text, "hit the line cap" is the only test; better one empty expansion than text hidden with no way to find it.
     - The judgement and aggregation live in `hqActsModel.ts`, the view in `HQActs.tsx`. The action stream is filtered core-side
       (`/api/hq/events?acts=1`); client-side filtering after the fact sees only 3.9 hours (the 200-record cap eaten by wakes).
   - Console: the conversation with HQ (ChatView). A clear is a seam (hq-console-history, 2026-09-15: 「每次只能展示上一次 clear 后的一点内容」): HQ starts over often, each start a new session log, so the console showed only what came after the last one. The serve stitches the session before it on request (`?earlier=N`, following the `hq-session` audit chain), the seam reads `— 新一段对话 · 23:03 /clear —`, and 「▴ 载入上一段对话」 sits above the oldest turn while one more is known; each tap is one more hop. A worker's Detail has no chain and offers nothing. The process must be visible while it runs:
     - Tool calls are secondary: live and historical groups both start folded as a quiet grey summary. Commentary and the existing elapsed-time indicator keep a running turn visible. Only a reader's tap opens the call list; later updates and turn completion preserve that choice (`ui/chatSteps.ts`).
     - Before a single character arrives, "thinking… 42s" still shows. It must carry a duration: "working" cannot distinguish "thinking" from
       "hung", and only the latter deserves an interruption. Without a start time write only "thinking…"; never invent a duration.
       Once output arrives, the Live card that replaces it carries the same duration in its title ("Live · 42s").
3. The command deck is permanent: chips + Composer in all three sections. With a decision card selected the chips become `帮我回复`/`看它在干嘛`/`让它继续` (reply for me / show what it is doing / let it continue).

**Usage (UsageSheet) · §17.2**: entered through the header's `用量 ›` (usage) door (beside the board and the knowledge base).
It exists because when the redo above pressed three sensor rows into one, the justification was "the details are in the usage view",
and the phone had no usage view at all: the radar reads `/api/usage` only to colour the HQ disc,
and the header's USAGE row was the only place on the phone quotas could be seen. That justification was right for the header and wrong for the phone;
this page is the missing half.

- Quotas group by agent, the name said once, in the app-wide spelling (`Claude Code` / `Codex`),
  and window rows are called what they are (`session` / `week (all models)`; in Chinese, worded from the serve's `kind` as `会话` / `本周（全部模型）`, with the reset written as a local date from `reset_unix`, and the machine's warning from `warn_key`, 2026-09-15: the agent prints English and a launchd serve has no language, so the phone words all three itself). It used to be flat, every row repeating
  the registry's lowercase key (`claude session`, `claude week (all models)`),
  while the session rows lower on the same screen spelled the same agent `Claude Code`.
- Each window's bar takes the anatomy of claude.ai's plan usage page (usage-bar-tiers, 2026-09-17: the commander pointed at it and chose blue from the canvas in `docs/design/mockup/usage-bars/`): 6pt high with round ends, the track a pale wash of the fill's own colour with a hairline edge, a round dot as the least a non-zero value draws, and the figure written `已用 N%` / `N% used`. The colour is the core's `tier` and nothing else: blue (`#4177D0`, `#5E8FE3` in dark) for an ordinary window, amber when the core warns (a weekly window past `limitsWarnPct`, 85% by default; a session never), the status red at 100%, where the agents on that plan stop, with the figure in the same colour. This is a stated exception to "colour encodes status only", on the same ground as the activity greens: it is a chart of Claude's own plan, and it reads the way claude.ai draws it. The page never judges a percentage itself; an older serve without `tier` gets red at 100% and no amber.
- Icons are for identity only: quota groups and session rows wear the agent's real icon (taken from the radar row; `/api/usage`
  itself carries no icon hint), falling back to the neutral letter mark. The machine rows' icons are status glyphs
  (`⚠` over the line, `·` normal), because DESIGN §1 requires status to be triple-encoded as colour+shape+glyph,
  and those rows had colour only. No icons added for looks; the keys already say disk/memory/load.
- "Tokens by day" became the year at a glance (usage-activity, 2026-09-15: 「现在只有一周，信息不紧凑，而且感觉不够丰富」, with GitHub's contribution graph as the reference). Three figures (today · last 7 days · all since the ledger's first day), a stats line (peak with its date · streak and best streak · daily average · active days), then one of three pictures of the same series behind `按天 / 按周 / 累计` chips: a calendar heatmap (width-dependent on a phone, up to 44 weeks on an iPad; weeks across, Monday to Sunday down, months above, today ringed, a tapped day read out beneath with its per-agent split), weekly bars (the running week ringed rather than inked darker: the greens carry magnitude everywhere), and a cumulative line. Zero is gray. Seven fixed greens start at 1, 250k, 500k, 1M, 2M, 4M and 8M output tokens per day or week. The numeric key sits above a wrapping daily breakdown. Terminal glyphs keep a relative scale. The Mac reader draws the same block at 44 columns and `gtmux usage --activity` in the terminal, all from one `history.activity`. Canvas: `docs/design/mockup/usage-activity/`. An older serve keeps the seven-day bars below.
- "Output so far" became "tokens by day" (usage-daily-totals, 2026-09-14). The commander pointed at the block and asked for the sum everyone actually wants: today's and this week's tokens across every agent. Two hero figures, a seven-day bar chart (one neutral series, since colour is status only; thin bars, today's in the stronger ink, direct labels on today and the tallest day, weekday initials beneath, no legend for one series), then the week's split per agent. The core attributes each message to the local day it happened, so the sentence below no longer needs saying. The old bullet is kept for the record:
- "Output" was not a billing period, and the line under its title said so. That number is the sum of output across this agent's
  running sessions, each counted from its own start: a session three weeks old contributes three weeks.
  It has nothing to do with the "quota 27%" block above, and the layout would suggest it does, so that sentence must be there.
- The order copies `gtmux usage`, so the CLI and the phone answer the same question in the same order:
  ① quota (the number no local arithmetic can produce) → ② who is burning it (per-agent totals first, then the sessions themselves)
  → ③ the machine (the one thing that can stop all of the above at once).
- Sessions sort by "trouble": those the core alerted on first, then by burn rate, then by context share.
  You open this page for the alerted one; a large but idle session is just history. Ties break on pane id,
  so reading an unchanged fleet twice gives identical results.
- Amber follows the core's tier only, never this page's opinion that a number looks high.
- Lead with the conclusion (2026-09-10). This page was "section titles + flat lists", while the two things the reader wants
  (which window is tightest, and whether the machine is about to stop everything) sat on row 3 and row 25: that day, 18 session rows pushed an
  amber disk alert off the screen. Now a card at the top says both in one sentence; the section order below is unchanged to the letter.
- Quotas draw as bars, and resets say "how long until". `9%` and `76%` weigh the same as two numbers; a bar's length speaks first.
  The bar is neutral grey: in this product colour means status only, and amber still follows the core's tier alone. The reset time changed from a wall clock
  (`Sep 11 at 10:59pm`) to "resets in 1 day 7 hours", with the wall clock kept after it. **No `reset_unix`, no conversion**:
  that English date string carries no time zone, and parsing it means inventing one on its behalf.
- Sessions split by "burning or not": the alerted and the genuinely producing are listed; the parked fold into one count row.
  The alerted are never folded, however quiet; that is the entire point of sorting by trouble.
- ctx is said once per row. The core's alert text (`ctx 99%`) and this page's own `Math.round(ctx*100)`
  `ctx 100%` once sat side by side on one row; the subline is freed to say "what it is doing now".
- The three machine rows carry resource icons (2026-09-10, overturning "no icons added for looks" above). The icon says only which resource
  (a disk platter / a memory stick / a gauge), and nothing about whether it is fine; status is still triple-encoded as colour + `⚠` + wording, DESIGN §1 still holds,
  only the "shape" channel moved from the icon to the `⚠`. The first memory icon was a chip with pins, which blurred into a gear at 15pt; it became a memory stick.
- Quota groups no longer learn their names and icons from session rows. The core adds `agent_name` to the windows in `/api/usage`
  (from the agent registry, the one place names are declared), and `/api/icon` accepts registry keys too. The phone used to learn each agent's spelling from
  session rows, so an agent with a quota but no live session could not be learned: the Codex group showed as lowercase
  `codex` right next to `Claude Code`, and the icon request went out with that key, so `/api/icon?agent=codex` returned a flat 404.
- The door is permanent even though the summary is conditional. The header's "context" row disappears when nothing is moving,
  and by design it is dropped when the machine goes red, exactly when those readings matter most.
  So the door into this page stands on its own rather than hanging on that row.
- The rules live in `usageModel.ts` (testable); the view `UsageSheet.tsx` only draws.
- A live usage read on a Mac with many panes can take over 30 seconds. The phone's
  Usage read uses its own longer deadline, while other resource reads keep their normal
  cadence. Loading explains the wait. A failed read is a compact card below the sheet
  header with a specific next step and an explicit Retry where useful; technical
  details start folded. A refresh failure leaves the last successful figures visible
  and labels them as previous. A valid empty report, an older serve's 404, and an
  access refusal are separate states; none becomes a zero-usage figure.

**Knowledge base (KnowledgeSheet) · §17.1**: entered from the header's expansion (row 5 of the table, `KNOWLEDGE  353 条 · 7 待带走`, 353 entries · 7 to take,
adjacent to the board: working memory and long-term memory side by side). On a real device it is 330 entries / 7 topics; the phone answers three questions in order and does not try to be a browser:

1. What does it owe me: promotions waiting to be taken come first, oldest at the top. This is the only step in the whole knowledge lifecycle stuck on a person:
   the chief of staff can judge an entry charter-grade and write the brief, but only the person who takes it knows it landed.
   Overdue uses the same line as `gtmux doctor` (about two weeks); two places giving different answers about one queue leaves the reader trusting neither.
2. What did it just learn: the most recent entries. A wrong entry does not lie still: it is echoed into every dispatch, so it repeats.
   Spot-checking what was just written is the cheapest way to catch it, and it is "reading", exactly what a phone is good at.
3. Where everything is: topics with counts, empty topics omitted (the six built-in topics exist on every machine; listing them is five empty rows weighing on
   the one with 137).
- The shared phone/iPad reader leads with a wrapping title, age and actual use state. A literal first prose paragraph becomes **Key guidance**; current **Details** start open, **History** and **Record details** start folded. These are ordered, unchanged source slices, not generated summaries. Only complete supported history titles outside code can split history. A following peer/higher heading keeps the whole body open, so current rules cannot be hidden in History. Reference definitions and HTML comments keep one Markdown scope, preserving links and hidden annotations. No entry text is rewritten or discarded.
- Kind, provenance, audience, language fallback and recorded destinations remain in **Record details**. A reading-width cap and the app's light/dark palette apply in both layouts.
- Existing audience eligibility (`actsFor`) chooses at most one sticky primary action: **Prepare feedback**, **Write instructions**, or **Record result**. Other eligible actions use the shared **More** menu; **No longer applicable** is last. Opening feedback only opens the prefilled draft URL; it does not create or publish an issue. The person records a real result separately.
- Mutation forms keep the existing second confirmation, viewed revision and verbatim refusal/draft behavior. Menu dismissal cannot trigger an action for another entry or source. Promotion and freeform entry writing remain on the Mac/CLI.
- Entry reads show explicit loading, a 15-second whole-read deadline and an actionable retry. Changed source/entry, cancelled and late reads cannot replace the current entry. Refreshing keeps the last readable revision; a failed refresh never implies an empty record or repeats a mutation.

**A copy of HQ's records (Settings → HQ records; "memory" until 2026-09-14)**: HQ's records are the only irreproducible thing in gtmux's hands:
a situation board edited for months, a curated knowledge base, a seeded-once-never-overwritten `LOCAL.md`. The Mac now keeps local snapshots,
which guard against accidental deletion and cannot guard against the disk.

The Settings explanation calls the board **Current work** and the knowledge base **Saved
knowledge**. It names the two instruction files by owner: **Your instructions**
(`LOCAL.md`, preserved on update) and **gtmux instructions** (`AGENTS.md`, regenerated on
update). The short phone-copy note says when the copy was fetched
and how to export it; the full restore archive must not be presented as a move to a new
Mac. The selective move design is in [hq-move-between-macs.md](hq-move-between-macs.md).
The phone's exported `.tar.gz` is not passphrase encrypted; the row and explanation say so
before the user sends a copy to Files or another app.

The phone is the answer that needs no configuration: it is already paired, and the files in this app's `Documents/` directory
are already in the iPhone's own backup. Nothing to set up, no account to create, and the copy comes back with a new phone.

An honest boundary, said on screen: iOS has no public API for "when did the last iCloud backup run". The app can say the file is within the backup's scope;
it cannot say a backup ran. So the same group offers "Export this copy": save it yourself to Files or iCloud Drive, the version you can
see with your own eyes, in one tap.

- Owner only: this is the board + knowledge base + `LOCAL.md` packed into one file; a share link only shows someone a pane.
- The row says how big, beyond a mere tick: "backed up" and "2.6 MB of irreproducible notes backed up" are two different sentences.
- A failed fetch reports loudly (Alert), never silently: a silent failure on a backup page lets someone believe they have a copy they do not.
- Natively, download to a temporary file and move it into place whole; a half transfer must never replace a good copy with half of a bad one.

**Rules of the board reader (`BoardSheet.tsx`)**: it is a long document (the real board was 842 lines, 48,000 characters when this was written), so it is read as an outline rather than a card:
- The outline must reach the level entries actually live at. The board's `##` are only two sections, holding 4 and 26 `###`; cut at `##` only and
  the reader sees two rows: folded, a black screen; expanded, a wall of 26,000 characters (the 2026-09-06 report was exactly this). So
  `##` sections, `###` entries, both levels foldable.
- The two-level outline is the "performance optimisation". Measured on the same board: the whole section 1317 text nodes / 78ms; only the 26 headings
  80 / 3ms; one expanded, 54 / 2ms. So no loading page here: a spinner is for work that cannot be avoided,
  3ms is not worth announcing, and announcing it would cover for a render nobody asked for.
- The order is always the author's, never sorted (HQ pins "read this first" at the top; sorting would call it the oldest).
  Fold headers carry a count bubble on the right: report this section's own content first (table rows / bullets) and only when it has none, the entries under it.
  A heading is a promise: under `① 现状 — 在跑的 pane` (current state, running panes) sits a 13-row pane table plus four subheadings;
  counting subheadings turns 13 into 4 and hides the number the heading just asked about.
- The expansion state is seeded once, on first entry. The board is polled, a new array every few minutes; resetting with it
  means the entry the reader is looking at snaps shut by itself.
- The document's own `# title` is not rendered; the subtitle says only updated N ago · read-only.
- Inline code gets no background block here (`calmEmphasis`), and is set at 85% of the prose around it (2026-10-07, the user's markup of a knowledge entry): Menlo's letters are wider and taller than the system face's, so at nearly the same size a token read as a different, larger font. The knowledge sheet renders entries the same way.
- Tables wider than 3 columns stack row by row (`stackRows`), and each row folds on its own, folded by default (`foldRows`).
  The board's pane table is a table with paragraphs in its cells: one pane's "status" column alone runs several screens, and 13 panes spread out
  are something nobody scrolls to the end of, with the pane you want buried inside. Measured on the same board: section expanded, rows folded
  2,490 characters / 138 text nodes; all 13 rows open 24,509 / 637.
  A folded row prioritizes an explicitly labelled task, with the original pane ID and location underneath. Without a task, it keeps the first cell as its title and the first nonempty field as context. No summary or live status is invented.
  The folded row is a "row" rather than a "card": a card is for holding a group of labelled fields, and with the fields hidden it is only a shell around
  a short line; thirteen stacked read like a pile of boxes instead of a scannable list; when expanded the card returns and says where the block starts and ends.
  `foldRows` is opt-in: tables in the chat are small and part of a sentence, and folding them hides the answer.
- Section, entry and pane-row disclosures share a 16pt stroked chevron at the trailing edge. The entire header is a button with a touch target of at least 44pt, press feedback and an accessible expanded state. Long prose uses labelled Show full text / Show less buttons, not isolated carets.
- Expanded pane fields place their label above selectable text. Known board column labels follow the app language; unknown headings and all source values remain unchanged. Long field values reveal in place without opening every pane.
- Empty entries offer no disclosure. A decision body lifted to the top is not repeated in the outline; any child entries remain accessible. Heading and pane-identity keys preserve expansion when differently named entries are inserted during polling.
- gtmux supplies the words; HQ does not translate on the fly: the two sections are fixed as `① 现状` / `② 交接记录` (current state / handover record), the columns fixed as
  `pane / 在做什么 / 谁派的 / 优先级 / 状态 / 等你定 / 教训` (pane / doing / dispatched by / priority / status / your call / lessons; hard-coded since playbook v22). **Give it the words; do not let it translate.**

Segment labels carry their own signals: `该你拍板` (your call) carries an amber count badge, `参谋长做了什么` (what the chief of staff did) carries a dot when there are unread actions (unread fleet events do not light it: lit for something that is not the section's subject, it sends people to the wrong place); the section you are not looking at must
announce itself too. On entering the page: someone waiting → land on "Your call" (that is why you tapped in), otherwise land on "Console".

The full-screen exit control is an icon: four inward-pointing corner marks (`ExitFullScreenIcon`),
brand cyan `#06B6D4`, a 28pt button + 15pt icon, positioned by the safe-area top. The icon keeps only the four bare corners: before, each corner
was "corner mark + a diagonal", 8 paths in all, blurring into a blob at 15pt (2026-09-07, 「太丑了，也太大了」, "too ugly, and too big").
The general rule for small icons: remove strokes and keep the size.
No single diagonal arrow (tried and replaced; alone it reads as "resize" rather than "leave"); no `✕` either,
since `✕` beside a large body of text reads as "close this content", and there is nothing here to close. Brand colour because it floats over a full screen of terminal output and
must be findable. Spoken action names belong in `accessibilityLabel`, optional context in `accessibilityHint`, and automation identifiers in `testID`; e2e locates by the identifier, never by an opaque spoken label.

Back-to-bottom is "an arrow + a bar" (`ArrowToBottomIcon`): a bare `↓` says
"scroll down"; only the bar beneath it says the end, and this key goes all the way there in one press. The colour is brand cyan
`#06B6D4` for the strokes, never as a fill: it pairs with the exit-full-screen control at the top left and stays clear of the status language;
cyan means `working` on every surface, and a saturated cyan blob floating on the terminal would be read as a status.

**No section may be "a bare heading + blank space"**; an empty state must be a sentence.

In the phone's radar, HQ = a draggable floating disc (`HQDisc`), no longer a card at the very top. HQ is the meta layer (above the fleet),
so it floats over the list and does not scroll away, rather than being squeezed in at the top as "another card" (which looks too much like a session).
Draggable anywhere on the screen, the drop point persisted (`AsyncStorage`, remembered across launches); tap = enter HQ, drag = move (distinguished by a displacement threshold).
Holding the disc for 500ms opens an anchored **Usage / Knowledge base** menu with haptic
feedback. Choosing a destination dismisses the menu before opening the existing current-Mac
sheet on the HQ page. VoiceOver exposes the same named actions. Moving beyond 5pt cancels
the hold and cannot become a tap, even after returning to the starting point; interruption
and unmount cancel timers. The menu requires an available HQ; otherwise holding shows the
start explanation. Initial resource reads show loading or retry feedback rather than a false
empty page. The compact iPad and Demo share this behavior; the regular iPad sidebar retains
its existing HQ card and resource doors.

Inside the disc: the gtmux brand mark + an "HQ" letter mark stacked (the logo alone does not point clearly enough; the mark names HQ, the logo stays).
The disc cannot hold the synthesised headline, so the intelligence headline moved to the HQ page (the accessibility label still speaks the current state). The phone radar (real and Demo)
both use the disc: Demo shows new users what the real radar looks like and must match the device (Demo once kept `HQCard`, so when the app switched to the disc
Demo fell behind and users would take it for a second UI). Only the iPad sidebar (`RadarPanel`'s sidebar form) still uses `HQCard` (a floating disc does not suit a permanent sidebar).

The disc's state model (`HQDisc`'s `discState`, highest priority wins; iron rule colour = status): red = needs attention (a decision or
a real resource bottleneck), the badge telling which:

| State | Condition | Ring | Centre/badge | Tap |
|---|---|---|---|---|
| Not started | no HQ session (owner only, and connected) | grey (whole disc dimmed to 62%) | `?` badge | explains what HQ is + how to start it on the Mac (the phone is remote, it cannot spawn) |
| Your call | HQ itself `waiting` | red | `!` | opens the HQ page |
| Someone is waiting | ≥1 worker `waiting` | red | count | opens the HQ page |
| Resource bottleneck | the machine at the **red tier**, a real bottleneck (`/api/usage` `resource.machine.tier==='red'`: disk critical / memory critical / load saturated; radar slow poll 25s) | red | `⚠` | opens the HQ page |
| HQ running | HQ itself `working` | cyan | — | opens the HQ page |
| All clear | otherwise | green | — | opens the HQ page |

Priority: your call > someone is waiting > resource bottleneck > running > all clear. Not started renders even without an HQ (grey disc +
explanation), but only once `conn==='live'`, to avoid flashing "not started" while connecting.

**Only the red tier turns the disc red (the low-noise iron rule)**: a soft amber hint (say 37GB free, below the 50GB amber line but far from empty,
or memory `warn`, load 1.0~1.5× cores) does not turn it red. The reason: red = "your call / act now"; a background disk hint painted the same red as
"a session is waiting for your input" makes the user think HQ needs them, and they tap in to find nothing (this was hit for real). Amber lives only on the HQ page /
the usage view, never on the "one glance" disc. `resource.machine.tier` is produced by Go's `WarnTier` (`amber`/`red`, omitted when normal),
and `disk_use_pct` samples the data volume `/System/Volumes/Data` (the read-only `/` would give a capacity % that is badly low and misleading).

One recognition token across screens (menubar-hq-state-parity): the menu bar's HQ card avatar is now the same circular HQ badge
(brand + "HQ" + status ring), with exactly the six-state priority of this `discState` (Swift side `AgentStore.hqState`,
resource likewise red only at the red tier, soft amber stays amber). The only difference is the container: the phone is a draggable floating disc, the menu bar a card avatar
(a popover is a fixed panel, nothing floats); and the menu bar's absent state can shell `gtmux hq` directly (the phone is remote and can only explain). When changing
the state model/colours here, sync the menu bar's `HQMedallion` and DESIGN §12.

Three screens (menu bar/phone/web), one mental model: verdict + your call + conversation, scaling with the screen. Implementation in `HQDisc.tsx` /
`HQScreen.tsx` + the pure logic `hqZones.ts`.


---

## Implementation alignment notes (2026-07 · round F)
See ITERATIONS-2026-06.md §F. Key points: billing moved entirely off the phone (the only purchase point = the Direct redemption code on the Mac); Servers grouped in two tracks (MY MACS / guest connections); Composer resting key row ⌨|Tab ↑ ↓ ⏎ ⌫ Ctrl-C Esc|quick replies▾ history (the user-facing copy has been 「常用语 / Quick replies」 since 2026-08; the internal code name stays snippets), the hard-coded 1/2/3 removed, replies belong to ApprovalCard (/api/options 1..N); Enter = newline, ↑ sends, ⤢ full-screen compose, attachments staged and uploaded on send; notification quick replies = three fixed digit keys without Enter; Settings = Moshi grouping + PickerSheet, owner items hidden from guests; iPad = the same app's regular shell (since 2026-09-12, §5); the HQ entrance in the phone radar = the draggable floating disc (`HQDisc`, logo + "HQ" mark, a 6-state status ring: not started grey / your call red ! / someone waiting red count / resource bottleneck red ⚠ / running cyan / all clear green; tapping when not started explains how to start it; the intelligence headline moved to the HQ page; Demo matches the real radar with `HQDisc`, only the iPad sidebar keeps `HQCard`, see hq-meta-layer).

See [offline demonstration coverage](demo-mode.md) for the current fixtures and intentional host-administration exclusions.

- Demo mode (mockup §18): a full-function demo with no server (the App Review path). Iron rules: visibly sample data (the DEMO chip throughout), never mixed with real data (Servers has no entries), reset on every entry, every step guiding to "Pair your Mac". Demo renders the real shells (since 2026-09-12, SURFACES.md §3): `SplitShell` on iPad, `RadarPanel` on the phone; exit / sample banner / pair button are the panel's `demo` prop; it is no longer allowed a radar of its own (falling behind the device twice was caused by having one). The script's main line = the 30-second core loop: see one waiting → tap in → press 1 to approve → tests finish → the radar turns green with latest. Refinements in ITERATIONS §F7.
  - Demo must be the same as the device radar (settled 2026-08-12, after two failures for this very reason):
    Demo is the only version of this app a reviewer sees, and a new user's first impression. Every product capability the device radar has,
    Demo must have; the 2026-08-12 audit found three missing: the fleet count row, the "waiting only" filter,
    the "all panes" browser (`demoClient` did not even have `panes()`; the whole surface did not exist on the review path),
    and "all panes" is precisely a capability the store description names. Also, tapping an ordinary pane fell into a "(no live screen)" dead end,
    now given a credible screen.
  - Demo-only things stay: the sample banner, the "Pair your Mac" button, the close button; these are demo scaffolding rather than product differences.
  - Chrome drawn on both sides is extracted into one shared component, never written twice. §17 already recorded Demo falling behind the disc redesign because it kept its own
    `HQCard`; this time's count row/filter is the same mechanism. `ui/RadarSummary` is now shared by device and
    Demo, and `demoPanes()` is derived from `sampleAgents()` rather than a second table; derived things do not drift.


## 18. Server mode (display only, no control)

When the Mac is in server mode (lid closed, not sleeping), the phone must show it at a glance and **offer no switch**.

- Presentation = a thin ring around the connection dot: the same colour as the dot (connected green / reconnecting amber / offline red),
  shown only while server mode is on. Same colour by design: it reads as another state of the same indicator, with nothing new to decode. The VoiceOver label appends "server mode on".
- No chip, no list row, nothing in the radar: server mode is a machine state, and the radar lists agents.
- The Servers page (my Macs): the currently connected Mac, if in server mode, gets the same ring around its connection dot
  (its VoiceOver label appends "server mode"; the row stays one line, like the radar's ring). Only the connected one is marked: a Mac not connected cannot be asked, and inventing a state for it
  is worse than showing none.
- The "Share & devices" page gets one read-only status row, shown in three cases: on; lapsed; and unknown (the Mac cannot read its sleep setting) while gtmux's record or guard is in place, which the row says instead of reading as off and without a time on. It carries how long it has been on · power/battery (stating "sleep resumes automatically at 20%")
  · alerts for a lapsed state or a missing daemon. No buttons at all: the ring in the radar is the "glance layer", this row the
  "sentence layer", and both only inform.

Why there is no off switch (settled 2026-07-31; an earlier version had one): turning server mode off can be requested remotely without a password,
but enabling again requires administrator authorization at the Mac. The UI decision avoids a switch that can only turn it off.
The owner API and client keep that capability, which writes an unprivileged request for the guard; success means the request was
accepted, not that sleep has already been restored. It is deliberately not wired to UI.

Freshness: the ring and the row re-read `GET /api/awake` when the live stream says server mode changed
(its `awake` event) and when the stream comes back, since a change may have happened while it was down. The
30-second poll stays as the fallback, because the hint is not guaranteed to arrive: a Mac that actually sleeps
takes the stream with it. What is shown is always the document's answer, never the event.

States and edges: no server mode → no ring · guest token → even reads get 403, entirely invisible ·
remote enable → the server answers 403 to every client (must be authorised on the Mac).

### Radar and Codex instruction layout (2026-10-09)

The radar reserves 96pt for the floating HQ disc once via an iOS content inset (container padding on Android), without adding a measured viewport-height minimum to virtualized content. The list still fills the viewport and allows vertical bounce for pull-to-refresh. The iPad sidebar reserves zero disc clearance. Footer counts explicitly describe sessions in collapsed sections, not a fraction that can be mistaken for missed discovery.

Opening the Codex instruction reader never enlarges floating terminal chrome: its entrance stays height-bounded, the full instruction scrolls in a separate safe-area sheet, and a newly received instruction dismisses the old reader. Phone and iPad share this component; the reading column is capped at 600pt. Recognition, raw full-screen capture and session discovery are unchanged. OpenAI's published TUI configuration reference does not document a dedicated pinned-prompt switch; alternate-screen and raw-output settings are different controls. We do not rewrite the user's Codex configuration to compensate for App layout.

When content shrinks or the viewport grows, an offset past the new content end is clamped to that end. Offsets within history and negative pull-to-refresh offsets are preserved.

### Footer notices (2026-10-10)

Background-task controls and send-failure cards reserve 8pt above their border and 12pt inside it. Send-progress text has 10pt top padding. Refusal text uses explicit line spacing, and its dismiss button has a labelled 44pt target. These shared phone/iPad components keep the notice distinct from the terminal while preserving drafts, retries and task navigation.

The Usage and Knowledge reader close controls are labelled actions with 44pt targets. Knowledge search and clear-search expose readable labels, never internal test identifiers.

### Paired-device identity (2026-10-10)

Phone and iPad share the read-only owner roster. They display `nameIsCustom` labels
literally, use Browser for generic browser labels, and state “Client details unavailable”
when platform metadata is absent. Native iPad requests send `X-Gtmux-Client: iPadOS <version>`;
iPhone requests retain `iOS <version>`. Browser family takes icon precedence over the
OS in browser metadata. Name editing stays in Mac Preferences under master-only
administration. No user-assigned system name entitlement is added.

### Foreground reads and diagnostic timing

Periodic read lanes cancel pending reads and pause in the background, then read
immediately on return. The live subscription follows the same lifecycle and ignores
callbacks after intentional closure. This policy does not apply to mutations.
Timeout records preserve the configured deadline separately from elapsed wall time,
which may include runtime suspension. HTTP 200 on a stream interruption is not an
HTTP rejection. The diagnostic filter counts warning/error records, not distinct
incidents; records remain local unless explicitly copied or shared.

### Reply actions, attachment captions and server details

Copy/Share sit immediately below their reply, aligned with its text, using only
outline icons near the top of 44pt targets. Copy briefly becomes a checkmark and
announces completion; localized accessibility labels remain available without
visible text. Desktop question replies are normalized by the shared Go prompt
reader: a single reply shows the answer, while multiple answers retain their
question associations. Transport tags, JSON and input item IDs are omitted only
for a complete recognized envelope; quoted examples and unknown or partial
payloads remain readable as source text.

Chat uses a compact shared rhythm on phone and iPad: 8pt between turns, 4pt
between the parts of a turn, and no extra segment padding around the 44pt Activity
row. Incoming avatar artwork sits beside its bubble within the full 44pt target.
Message text, Activity and reply actions share the narrower gutter. Markdown's
existing trailing block space supplies the bubble's bottom inset; collapsed plain
text keeps its own inset. Date separators use less vertical padding. Font size,
line height, paragraph selection and the stable sender/receipt footprint stay
unchanged; compactness must not come from smaller or overlapping touch targets.

Selecting or re-editing a photo reveals the caption input and focuses it after the markup modal has fully
closed; cancelling an edit does not trigger new focus. On Android, focus waits for
the next frame after the modal is hidden. Server Details use a consistent label-above-
value layout; values wrap naturally and remain selectable, with actions beside the
field rather than competing for label width.

## Server access history
Settings → Manage server → Access history is available to owners on phone and iPad. Both shells share one API client, virtualized list and readable content width. Refresh/earlier-page actions distinguish unsupported, denied, expired and transient failures; late responses from another server are ignored. Compact date-grouped rows prioritize the operation, outcome, source and local time with seconds. Opening a row reveals selectable full device identity, address, method, HTTP code and duration. Filter categories stay readable while active values can wrap below them. See [coverage and privacy](server-access-audit.md).

The same screen offers Logs/Devices, exact full-ID/operation/outcome filters, and device-to-log drill-down. Device choices show full IDs; a native text prompt accepts an undiscovered historical ID. Summaries accumulate bounded pages with an explicit partial state. Counts are recorded activity, not complete request totals. Filter/server changes reset pagination and ignore late replies.

### Settings and remote-key icon legibility

Settings uses distinct existing outline icons: Info for connection status, opposing
arrows for switching servers and Copy for the local HQ archive copy. Phone and iPad
share these rows. In the composer, Up, Down, Return and Backspace use 24pt printed
key symbols centred in targets of at least 44×44pt; text keys retain 14pt labels.
Printed key symbols keep their icon size under Dynamic Type, matching adjacent vector icons; text labels retain text scaling. Spoken names identify each symbol. Key order, tmux payloads, disabled behavior and
brief local-tap feedback remain the same in both the session and HQ composers.

### Terminal layout transition

Wrap/Original changes first paint the shared gtmux loading mark, then rebuild the
row grid while retaining both scroll views. A history anchor records the captured
line, display-cell position and partial-row offset. Original scrolls horizontally
toward that character area; returning to Wrap uses the same area. Near an edge the
native scroller may clamp to the available content. A live-tail reader keeps following.
Intermediate native scroll/size callbacks cannot turn a history reader into a follower.

The renderer freezes snapshots during reflow, restores after commit even when content
height is unchanged, then resumes its existing snapshot policy. Rapid changes cancel
obsolete frames and retain the first anchor; unmount cancels remaining work. Active
native selection still defers changes. This is a client layout change, not a tmux
resize or recovery of missing terminal history. Component tests cover scheduling,
CJK anchors, equal-height layouts, live/history intent, polling and cancellation;
actual phone/iPad redraw timing and VoiceOver require separate device acceptance.

Phone and iPad share external-only history, source filters and summaries. The API client always requests and verifies external origin, including baseline queries; old servers require an update. Internal tools and unidentified history remain in diagnostics. Recording rules opens an accessible alert explaining coverage, sampling, retention and request acceptance.

## Connection marks and send receipts

The server list and detail sheet share a fixed 14pt vector connection mark. The filled/hollow dot and optional keep-running ring share one centre, so independent view rounding cannot shift them. Status words remain the accessible description; the mark is decorative.

An accepted text send to a working agent shows a concise terminal-delivery receipt for at most six seconds. A matching prompt in the transcript, a non-working state or a pane/server change clears it earlier. It does not mean the message is queued or still waiting; a late HTTP response cannot restore a transcript-confirmed receipt. Keys do not create it. Failure and uncertain-send recovery remain persistent. Phone and iPad share this behavior.

### Conversation block Copy feedback (2026-10-18)

iOS conversation long-press Copy retains its whole-block scope and highlights that block while the native menu is open. Dismissal, removal or changed text clears the highlight and invalidates stale Copy actions. Markdown formatting, inline links, text scaling and spacing remain in the existing Text renderer; a conversation-only native wrapper owns the menu feedback. This is not word/range selection. Android and other Markdown surfaces keep their existing behavior. HQ and approval controls speak meaningful localized labels; their old automation handles remain in testID. Store accessibility declarations follow [the separate evaluation procedure](../appstore/accessibility.md), not assumptions from these two controls.

## Launch identity and loading feedback

The light and dark launch views share a 112pt ink-ground pane mark. Neutral panes
remain visible in both appearances; the top-right pane retains the brand cyan.
`gen-launch-mark.swift` generates the 1×/2×/3× sRGB artwork used by both
`LaunchScreen.storyboard` and RN's `LaunchMark`. App icons and agent artwork do not change.
Native launch uses appearance-aware named background/foreground colours and a static
mark/name. RN aligns one loading grid with the native plate, places the settings
restore status below the name and exits immediately when ready. The launch grid
uses the plate's opaque neutral color and a slower three-second focus cycle.

On a tall screen the existing Dune opening excerpt and credit sit below the
status. Omit the quote below 560pt usable height, 320pt usable width or above
1.3× text scale. Only the wordmark stays fixed in size. Safe-area padding and
normal scroll flow keep progress reachable even in landscape and at large sizes.
The shared `LoadingMark` engine serves `BrandLoader`, page placeholders, inline/modal reads, buttons and pending-receipt indicators. It keeps the three pane shapes fixed and cycles a cyan focus through them with native-driven opacity transitions. Inverse buttons retain a contrasting highlight. The engine stays static until Reduce Motion is known to be off, pauses outside the foreground, and releases its observers/animation on unmount. The indeterminate
loading announcement is one accessibility element; decorative panes are hidden.
Pixel contrast tests cover the actual shipped mark and text checks cover both themes;
they do not substitute for native visual or VoiceOver acceptance. The isolated
`GTMUX_DEBUG_SHOW_SPLASH` capture flag is never part of an ordinary launch.

### Read feedback and notification sync

Read failures use a compact neutral explanation, a short Retry button and, when useful, a lower-emphasis secondary action. Keep existing content readable. The retry belongs to the scoped parent request, becomes visibly busy/disabled, and uses one decorative brand loader inside its labeled action. Do not lead with association, session-log or replay implementation details. Profile provenance stays in the existing disclosure. Legacy command records use the same conservative activity classification as current records: show a directly readable command and output first, with exact original input/copy still available.

Notification reconciliation coalesces unchanged in-flight intent and retains successful intent for 30 minutes. Only a changed subscription/credential/reported-address set, an eligible refresh or an explicit retry creates work. Failed automatic attempts back off from 30 seconds to 5 minutes with one foreground-only timer; backgrounding pauses it. Prefer a verified successful address only while it remains reported by the same pairing. Keep latest unsubscribe ordering, guest restrictions and transport-settling barriers. A pending owner Mac offers Retry notification sync in More; that explicit target may bypass cooldown. Real sync feedback uses the existing second status line without changing row height. Registration-route failures remain distinct from evidence of actual APNs delivery.

### Quiet session grouping

Activity groups are needs-you → errored (when present) → working → idle. Neutral `running` sessions without authoritative lifecycle evidence also belong to idle, retaining their grey dot and original timestamps. They do not create a standby group or assert completion. Errors, watched panes and external conversations keep their existing separate categories.


## Terminal Keys panel (2026-10-19)

The header pairs the panel title with a short pane locator. A reserved strip outside the scrolling grid previews one-shot modifiers and identifies the attempted chord while sending, on acknowledgement and during recovery. Only a confirmed send expires automatically. Another confirmation renews the interval even for the same chord. The iOS selection tick acknowledges local touch only. Ctrl+C/D/L/R pair an icon, usual purpose and fixed chord. Keep the controls and tabs pinned when space permits. In short or narrow layouts they scroll with the grid while Close and recovery stay accessible.

The terminal composer has one visible **Keys** entry beside the keyboard toggle, with
Navigation, Function (F1–F12) and Characters. Existing frequent controls retain their
order and use the shared server catalog when available. Ctrl/Alt/Shift affect the next
explicit tap only; they clear on tap, dismissal, target change, backgrounding or input
permission loss. Unsupported combinations are disabled with an accessible reason.
The panel preserves drafts and attachments and does not append Return. Selecting
Return or Ctrl+M deliberately sends Return; the Characters panel explains aliases.

The phone and iPad use the same component, with a 480pt cap, safe-area/height limits,
scrolling and at least 44pt buttons. It takes no global hardware shortcuts or IME input.
Close has a 44pt target. Selected modifiers use a solid fill. Navigation keys pair
vector symbols with short legends such as PgUp/PgDn. Spoken labels retain the full
names, and the terminal receives the original key IDs. Narrow and large-text layouts
reduce grid columns and wrap the shortcuts into pairs. The title, locator and key
labels follow the shared chrome text cap. Dynamic Type changes rebuild the layout.
While the software keyboard is visible in Detail, the session header, neighbours and
Chat/Terminal controls slide out together using its native animation duration. They
leave the accessibility tree while hidden. Dismissing the keyboard restores the
existing scroll-based chrome state, without resizing the content, changing mode or
losing a draft. Reduce Motion removes the keyboard-driven animation.
The browser uses the same catalog and a scoped, keyboard-accessible dialog. There are
no macros, modifier locking, repeats or offline queues. Old servers retain legacy keys.

Only input-authorized live tmux routes can send. A fresh Codex collapsed-question hint
may add **View question** without changing `working` to another status. Unknown hints
suppress that action. A receipt says **Sent to terminal**, never that the agent acted.
An uncertain result pauses further sends; an explicit retry reuses the exact original
ID/context. Changed/expired context cannot replay it. See the [HTTP contract](../../api/contract.md#typed-keyaction-forms-of-post-apisend)
and [research and acceptance boundaries](terminal-keyboard-research.md).

### Transcript activity disclosure (2026-10-20)

Tool segments use `ToolSteps`: a quiet grey summary on the reading canvas, without a card background or border. Live and historical calls both start folded. Expanding reveals compact icon-led rows; each action keeps its own monochrome icon. A call with no additional recorded input is a plain row, without a chevron or empty inspector. Real input/directory/partial-detail records can be opened one at a time. Long commands preserve line breaks, scroll horizontally, and copy exactly the displayed text; multiline input keeps a bounded vertical viewport. Partial and summary-only input remain explicit. Closing a group unmounts all rows and details. Updates preserve deliberate choices; the commentary and elapsed-time indicator still show live progress. Detail and HQ share this on phone/iPad. Reply actions sit directly after the final text segment, before any trailing tool calls, on the unboxed canvas. Sources and data limits: [research](transcript-activity-research.md).


### Compact participant identity

Participant dialogs fit settled content within a 600pt/viewport cap and keep long
details scrollable. Initial reads retain a labelled static placeholder. Known
provider brands use canonical display casing without changing raw/custom IDs. HQ
profiles explain the chief-of-staff role and separate recorded message identity
from the same connected radar's current supervisor. Missing message-time agent
identity is a secondary sentence, not a large empty fact. Current HQ details are
collapsed by default behind a 44pt disclosure, retaining the same server/live/unique
supervisor guards. The built-in DeepSeek whale uses 80% of the avatar width and
height on a full white tile, matching the Mac's optical inset; other agent images
and fallback monograms retain their layout. The global reply-fold action
uses brand-coloured Collapse all / Expand all text. See [profile scope](agent-profiles.md#hq-identity).

### Usage sources and balances

Usage renders quota windows and monetary balances separately, with each source’s observation time. Stale windows are neutral grey and excluded from the header/tightest-window lead. Native DSH session rows use agent/home/session identity when no pane exists. DeepSeek Account recharge/bonus amounts keep their exact decimal strings and currency, with an explicit unavailable/unsupported note instead of a zero placeholder. Installation and recorded plan tiers never imply current billing status.

### Foreground push reconciliation

Push registration reconciliation runs in the foreground. Leaving it cancels the current request as lifecycle cancellation, stops alternate routes and keeps synchronization pending; returning to the foreground retries through the existing queue. Real foreground deadlines and HTTP failures remain in Diagnostics. Mac-side route health is not phone-network acceptance.


### Usage scope and compact breakdown (2026-10-20)

Phone and Mac use Limits & balances → Output tokens → Sessions. Current provider capacity remains primary; historical quota bars, source gaps, recorded plan identifiers and observation times move into the adjacent History & sources disclosure, closed by default and still inspectable. The output chart owns a compact agent table with shared Today / Last 7 days columns and states its coverage: conversations recorded by the connected machine, not a bill or provider quota percentage. Monetary amounts retain currency and precision; unavailable never means zero. A lone ordinary quota is not repeated as a lead summary; alerts remain prominent. See [research and limits](usage-presentation-research.md).

Tool-list headings show the count once. Delegation rows prefer a recorded purpose; wait rows summarize only known millisecond request/limit fields, never elapsed time or success. Unknown or partial structured inputs use a neutral “Recorded parameters” preview. Preview and accessibility text are bounded, while the expanded inspector and Copy retain the original input. Agent/wait summaries use the reading font; code previews keep monospace. Profile subscription facts are labelled “Recorded plan”, not a claim about current billing. The quota lead uses “Quota used” and shares weekly/reset captions with provider rows; a legacy reset date is explicitly labelled without parsing its timezone.


### In-conversation interaction

Waiting shows the current prompt and safe numbered choices in context; answering folds the card, and resuming work removes it. There is no separate Interact mode or duplicate keyboard. Unrecognized prompts use the existing composer Keys and Terminal. App, iPad and Web share the read-only current-screen endpoint, preserving hook, scope and key-outcome boundaries. See [design and acceptance boundaries](session-interaction.md).

## Pending session questions

The host's advertised question action belongs at the conversation's upper edge, below the expanded header/mode controls, rather than among bottom keyboard shortcuts. Use a compact raised neutral card, a brand hairline/question icon, a clear count-aware reply title and a View chevron. The host currently supplies count and action metadata, not question text; do not fabricate a question preview or invent a new agent state.

The dock follows the existing header translation down to the upper safe edge when that chrome folds, remaining accessible while composing or reading history. It does not resize the viewport with a height animation; measured height only supplies content/controls padding. Phone and iPad share it. Full-screen reading retains its existing hidden-composer boundary. The composer omits its duplicate action when the session dock owns it. Preserve the same typed action, revision/context proof, permissions and uncertain-input lock; opening a question never auto-selects an answer.

Short landscape windows use a 44-point minimum single-line card, retaining the accessible hint while omitting the visual subtitle. Small action text uses the neutral foreground for light-mode contrast; the brand remains on the icon/hairline. Once the shared input gate accepts **View question**, dismiss the keyboard and open the in-app terminal to reveal the agent's picker. This does not persist a new preferred viewing mode, submit the draft or choose an answer. Failed/uncertain operations keep the existing input recovery controls.

Pending-question control labels use the existing `CHROME_MAX_SCALE` limit, retaining full spoken labels and separate unrestricted conversation text. Recreate only these native text nodes when font scale changes so their measured bounds follow the new glyph size.

Floating Collapse all occupies a plain 44pt strip matching the conversation background, with no border, rounded box or button fill. Reserve that strip above the first message, and cap its fixed control text with `CHROME_MAX_SCALE`; scrolling messages pass behind the strip rather than overprinting the action. It still follows header translation and clears the full-screen safe top.

### Repeated pairing (2026-10-25)

Pairing is admitted once per operation, including callbacks in the same frame. A new
valid owner code refreshes the saved endpoint in place and preserves its local name,
notification setting, order, alternate addresses and route. Identity is the canonical
URL or a previously authenticated alternate from `/api/addresses`; there is no global
server UUID. A display name or Direct location is never identity, and unknown DNS/IP
aliases stay separate. Bare hosts default to HTTP port 8765; pasted full URLs retain
their scheme, standard port and Direct path.

The complete list and selection are serialized into one Keychain blob before applying
state. A failed native write leaves the previous connection usable and offers **Retry
saving**, keeping the redeemed credential only in the open sheet's memory. Leaving or
losing the reply requires a fresh code; used, expired and pre-restart codes remain
refused. The 15-second enrollment deadline includes the body. Canceled or obsolete
operations cannot save or switch the target, and old-credential HTTP/SSE callbacks
cannot alter the replacement connection. Scope and pane-grant snapshots belong to
the credential too; a new guest's failed scope query never keeps old owner controls,
and the previous credential's rows and connection verdict are cleared. Cancel is disabled while a native write is
committing. Success dismisses the add sheet, including re-pairing the current URL.
The camera window shrinks in short landscape windows so the title and Cancel remain
reachable. Validation levels and remaining device checks are recorded in
[the pairing audit](../testing/repeat-pairing.md).


### Fixed controls and system text-size changes

Radar rows/section headers, live disclosure, reply folding and composer key labels
use the existing chrome text limit through `ChromeText`. Its native text node is
recreated when the system font scale changes so cached line measurements cannot
clip new glyphs. Parent state, drafts and disclosure stay mounted. Conversation
content and editable text retain their independent full text scaling; glyph keys
continue to behave like adjacent vector icons.

### Session trace tools

Chat / Terminal remain presentation modes. The separate 44pt session-tools control
opens Trace and the existing Diff when available. Plain shells have Terminal only;
readable external sessions offer read-only Chat and Trace. The HQ header uses the same
tools entry. Trace shares the parent subscription, preserving its draft and reading
position. iPhone uses full-width detail/return; iPad uses measured content width rather
than a device-name test. See [Trace](transcript-trace.md) for identity, history, frozen
details and acceptance boundaries.

### Bounded Diff reading

Diff uses a virtualized vertical list inside a horizontal scroller. Only a window of native rows is mounted; all returned rows remain reachable. Row metrics follow system text size. Structured patch lines are split into bounded display rows at Unicode-safe boundaries without dropping their tail. A compact single gutter shows the original old line for deletions and new line for additions/context; continuation rows do not invent source line numbers. Diff preserves recorded whitespace and code layout without a format control. Wrap changes only line presentation; syntax coloring remains and Copy preserves the original patch. Complete-code readers retain their own formatting controls. The unstructured legacy reader retains its explicit bounded-preview notice. Failed requests show Retry separately from an empty repository. Closing or changing panes retires earlier reads.

### Trace disclosures and detail modes

Phone and iPad share independent Turns/Calls bulk disclosures, individually openable
call runs and context records. Details use Overview, Preview, Raw content and Source
without changing the frozen-selection rule or creating another transcript subscription.
Narrow views retain full-width drill-in; wide panes retain adaptive split details.
See [Trace](transcript-trace.md) for provider coverage, scope, limits and acceptance.

### HQ overview briefing cards

The matter overview leads with board, knowledge and usage summary cards, using existing owner-only resource reads and presentation models. Each matter has a separate compact card: current state, title, recorded update or explicitly labelled current assessment, and a dated byline. Delivery is not completion. Phone layouts stack; wide panes share columns only when their actual width and text scale permit. Resource readers and the HQ console keep their navigation and editable drafts. Unauthorized reads clear private summaries; transient failures label retained readings. Trace leads with the selected session name and wraps complete recorded inputs, preserving exact copy and frozen selection. Wide overview cards flow together in priority order, so uneven group sizes do not leave an empty column. Fixed header labels use the existing chrome text-scale limit; content still follows the system text size.

### HQ conversation context (2026-10-31)

Talk to HQ is a single conversation on workspace-capable servers. It shares the overview's matter counts and keeps that snapshot current; waiting agent sessions are not a second HQ attention queue. The Overview back action carries the actual pending-matter count. Resources, machine details and HQ updates stay on the HQ overview rather than repeating inside this conversation. Legacy servers retain a bounded, collapsible context area. Phone and iPad share this behavior; the modern iPad conversation omits the legacy waiting-session inspector. Old-server fallback labels that separate concept Waiting sessions. HQ logo and fixed navigation typography match the overview. This supersedes the earlier always-standing resource-door behavior inside the conversation; overview summaries remain directly visible.


### Code reading controls (2026-10-31)
Tool details, Trace Preview and Markdown fences share native selectable syntax coloring and wrap within the viewport. A dedicated wrapping reader opens long tool input and freezes that recorded source until closed; Copy preserves its complete recorded text. Compact Partial/Summary markers replace explanatory actions. The horizontal drag handle and global Trace reading-help footer are removed. On iOS 26 and later, a rightward swipe on a session uses the system's interactive back transition. Horizontal scrollers keep priority and markup disables navigation. Other routes keep native edge-back. In compact split windows, drag from the left edge to reveal the list and slide back to keep reading. Diff keeps a contrasting vertical position indicator in a fixed viewport gutter, driven by actual scroll measurements without re-rendering its virtualized rows. The native horizontal indicator also contrasts with the dark canvas.


### Complete tool input and compact reading (2026-11-01)

Chat and Trace retain bounded input previews for polling. Expanding a truncated call
reads its original selected input on demand, scoped to the recorded session/home and
source record; loading/failure and retry stay visible, and Copy/reader actions cannot
silently copy an incomplete preview. Preview formats supported JavaScript/TypeScript,
JSON, HTML, CSS and YAML with two-space indentation and a compact line width. Unsupported
or incomplete code remains verbatim; the reader can switch to original text and Copy
always preserves it. Session text size changes by one point from 10–24 pt, shared by
Chat and Terminal and remembered across sessions, including keyboard adjustments. Old
11/13/15 pt index settings migrate by their actual size rather than reinterpreting indices.

Diff uses file cards with per-file and total change counts, independently folded hunks,
a single compact source-number gutter and the same syntax palette. A virtualized native list keeps large
changes bounded; structured diffs wrap by default and retain original-width reading.
A per-file reader and Copy retain the original patch, including every long-line display segment.
The range is explicitly the working tree, not an inferred last turn or full repository.
The browser consumes the same structure and mounts large hunks in readable batches.

### Adaptive reader navigation (2026-11-01)

Trace has a single outer Close. On a compact canvas, a leading Back to trace chevron
returns from record details; on a wide canvas, a trailing collapse chevron hides the
inspector. Resizing or large Dynamic Type keeps the selected record while switching
between these layouts. Its themed tree remains painted until the native dismissal
finishes; authorization and identity changes still retire old data immediately.

Trace, Diff, the complete-code reader, profile cards and anchored menus share a
foremost-overlay Escape handler. Escape first leaves Trace details, then Trace;
it does not also act on the HQ page underneath. A nested reader or menu temporarily
owns the shortcut. This is shared phone/iPad behavior, not an iPad-only screen.
Diff keeps six-digit gutters legible, caps metadata at the existing chrome scale,
and wraps its content inside the measured canvas at accessibility text sizes.

HQ conversations reached from the shared workspace retain identity, Back and session tools without repeating the workspace resource cards, brief or activity overview. Those readers remain reachable from the HQ overview; older servers retain the legacy overview fallback. Session-tools action icons precede their titles.

Trace progress uses the shared session-list primary name rather than a latest-reply excerpt. All turns begin collapsed, including newly arriving turns, until explicitly opened or found by a search. The full-screen chat actions float independently on a transparent, pass-through overlay rather than an opaque horizontal strip.

The image markup editor places the canvas between safe-area-aware toolbars. Move and native pinch zoom share the same image/annotation surface, with explicit zoom and Fit controls. A small canvas inset leaves each image edge editable. Annotation coordinates remain fixed to their initial image frame across viewport resize; exporting renders that original coordinate space at the original image pixel dimensions, independent of zoom and pan. Palette targets extend to at least 44pt and are named for accessibility.

### Shared code cards and wrapped scripts (2026-11-01)

Chat tool input, Markdown fences, Trace Preview and the complete-code reader share
`CodeBlock` / `CodePanel`, including language, format/original, exact recorded-copy,
wrapping and 44pt controls. Opening the reader freezes the selected call and retains
its appearance, selected script and formatting. Raw content never unwraps or formats.
Static JavaScript/JSON command fields and complete Python/Node heredocs offer separate
script previews. Full call is first and initially selected. Remaining views follow expansion order: each complete Shell command, then its scripts in recorded order; cmd is never assumed to be Python. Dynamic expressions and templates
with interpolation remain literal. Python compact formatting uses an offline syntax
parser; strings, comments, f-strings and statement suite ownership must remain identical
or the original text is retained. The browser consumes these same pure transforms.
Expanded call groups indent their child records and retain a connecting parent rail;
request/progress siblings return to the outer rail. Native and browser flat projections
keep their existing stable keys, virtualization and refresh anchors.


### HQ Board summary (2026-11-01)

On workspace-capable servers the Board card is a static current briefing: matter counts and the recorded summary, without a chevron or another board page. The original matters remain below. Local machine warnings from the existing usage read appear inside this card at both amber and red tiers, with their source severity and an explicit previous-reading label after refresh failure. No warning or healthy state is inferred from missing data. Knowledge and Usage remain actionable resource cards; the legacy board reader remains available for old-server compatibility. Phone and iPad share this presentation.

### Request failure history

Push registration failures are recorded once through the sampled request lane. Repeated identical failures retain their count; a changed HTTP status, deadline or failure reason is recorded immediately. Recovery includes the total failed requests and any repeats suppressed since the last entry. Each server and route remains independent. HTTP530 reads as an unavailable remote endpoint; a failed notification write remains unsynchronized. Successful registration records an action, without claiming notification delivery. Legacy diagnostic entries remain readable.

### Earlier trace pages

Trace retains source-session turn positions instead of numbering the loaded tail from one. The oldest loaded turn offers **Load earlier records** when the server supplies a history cursor. Each request reads at most 50 preceding turns and respects the same response byte budget; this is separate from HQ's earlier-session chain. App and browser reuse the transcript index and history merge rules. Explicitly loaded pages survive overlapping live updates, with the visible anchor and disclosure choices retained. A gap exposes **View latest** rather than joining unrelated windows. Failure leaves the current window in place with Retry. Older servers without cursors retain their bounded read-only view.

History reads do not enroll sessions, send input, expand guest permissions or change file access. Source replacement and mismatched anchors reject the cursor. Native touch, VoiceOver and physical-device behavior require their own acceptance evidence; component and browser checks do not establish them.

## Android platform adapters

Android shares the compact/regular React Native shells and the same semantic status, session identity, composer, Chat/Terminal, Trace/Diff, HQ and reader models. Native differences belong in Kotlin adapters, not duplicated screens or authorization. Android Back and IME follow system behavior; Ctrl bindings come from the shared keymap without stealing plain editing keys. Camera permission is requested at scanner entry and denial keeps manual pairing usable.

Documents reuse the scoped artifact/parent-image protocol and a single generated reader stylesheet. Platform Markdown parsers remain standard native adapters. Web content receives no bearer, filesystem access, general JavaScript bridge or network capability. Scripts require per-document consent. Exports use narrowly granted content URIs. A local HQ copy is not a verified Android cloud backup. The Android home widget is explicitly last-seen, carries no credential and clears across owner/guest changes. FCM is optional and separately configured; unavailable services/permission are visible, and old notification taps never auto-answer a current prompt. See [Android](../../mobileapp/ANDROID.md) for the build and delivery contract.

### Nested Markdown links and command inputs

Supported emphasis preserves actionable links, including scoped local-document callbacks and native range selection. Literal code and unsafe schemes remain inert. Chat and Trace use the same CodePanel command-input outline and source selectors. Commands extracted from submitted code are inputs only: they do not add executed tool calls or success claims. The shared Apple medium usage widget keeps provider identity on one line, aligns value with its window, and reserves a footer for source and reading time.

### HQ overview disclosures (2026-11-04)

Phone and iPad share one grouped overview. Each section shows visible / total canonical matters. A full-width footer states the remaining count and Showing X of Y, exposes expanded accessibility state, and reverses to Show less. Missing or stale summary IDs fall back to the first three valid matters; no matter lifecycle state changes. Diff settings, session tools and action sheets share the file-plus/minus icon.

### Recent conversation loading (2026-11-11)

Phone and iPad use the same recent-first Chat reader: request at most20 latest turns
before the existing byte budget, then fetch earlier source pages explicitly. Source
ordinals and record IDs stay canonical. Each expansion mounts at most20 additional
turns; a reader in older content keeps that window while the live tail grows and uses
Jump to bottom to resume following. Continuous latest snapshots retain observed intervening turns; a disconnected tail waits behind Jump rather than hiding a gap. Jump then selects the authoritative recent window and its earlier cursor. A temporary failure retains content with Retry;
401/403 retires the affected snapshot. Identity changes and unmount cancel the read
and its deadline. The initial loading mark says it is reading recent conversation.
The first cold source scan remains necessary; warm parser measurements are not
end-to-end phone timings. The existing default HTTP read remains compatible.

An authorization refusal retires every snapshot already observed for that reader, even when polling advanced during the page read or an older array is reused. Only a newer successful source snapshot restores content. Jump invalidates active pagination in continuous as well as disconnected history, retires its UI continuation and pending prepend anchor, and preserves valid continuous history for deliberate expansion later. A late page cannot enlarge the reset window or offset a new reader.

Explicit Retry in Detail and HQ retires any pending recent read and clears that reader's ETag before requesting a complete response. A successful response can restore an unchanged quiet conversation after a page refusal. Failed retries and superseded or old-reader responses cannot restore retired content. Regular polling and automatic Codex prompt refresh remain conditional and coalesce an in-flight read, so a slow valid response is not repeatedly cancelled. A 304 that reuses an already retired snapshot does not by itself lift the refusal.

## Local drafts and worktree review (2026-11-12)

A chat whose historical association is pending permits local draft editing and shows why sending is unavailable. The keyboard and expanded editor remain usable; Return, send, upload and terminal keys keep the remote-input fence. Draft persistence uses the observed conversation only as a local scope, preserving the draft when that same identity is verified. It does not supply control authority.

Diff identifies the actual Git worktree root and branch above its file/add/delete totals. Directories, files and hunks start folded; directory rows aggregate file and line counts. Native and browser views share one tree model. Expand a file/hunk to read, or collapse everything again; the complete-file reader preserves original source and line numbers. Untracked filenames are listed separately from code line counts, and a truncated response explicitly limits the statistics to loaded content. The root comes from the same bounded Git capture as the patch, including when the pane is in a subdirectory.

The full worktree path is owner-only. Shared guests retain the authorized branch and original patch without the new absolute host path.


### Live preview while history association is pending

A last-known transcript restricts conversation input, independently of the existing authorized current-pane read. Its working row still offers Show live view. The expanded preview identifies the current pane and the unconfirmed history association; it does not claim that terminal output belongs to the saved conversation. Explicit desktop-only readers, native sources and missing panes keep a status-only row. Detail and HQ scope captures to the exact API client and pane: switching either immediately retires the old capture, including late replies, before showing the new screen. Existing send, key, upload and strict session-binding gates remain. No additional polling loop is introduced.

## Conversation feedback (2026-11-14)

Empty, failed and read-only states stay distinct. Use one short state and a clear action, with no log-storage tutorial. Reload conversation has a visible 44pt target, immediately shows Reloading, blocks repeated taps while pending and reports another failure while retaining readable messages. Chat and Trace share the parent read; explicit reload retires the older read and requests a fresh body. External conversations keep their read-only and access checks.

Successful ingress feedback is a small check under the user avatar, inside its existing 44pt footprint, for at most 2.5 seconds from the first successful acknowledgement of that send identity. Leaving and returning uses only the original remaining lifetime, never a new 2.5-second window. It is removed immediately when the transcript confirms the message; recorded messages never retain a Received label. Sending keeps a small progress indicator; queued work keeps the concise Queued label. Their accessible labels retain the exact receipt state. Expiry only hides the successful mark, never drops a pending message, confirms execution or triggers a resend. The row and bubble keep their dimensions during this handoff. After a receipt, request the current transcript once without adding a fast poll. A newly recorded matching prompt takes over the existing optimistic bubble key and presentation, keeping attachment identity, content and scroll continuity. Old identical prompts cannot acknowledge a new send.

Launch processes group only adjacent equal sanitized presentations as name ×N, retaining actual process count and order. Show a short Last observed time. Do not infer a role from the executable name, expose omitted arguments or mix a current process observation into historical message facts.

### Tool detail reading

Recognized single shell input opens directly, with one Original arguments toggle instead of nested JSON, command outline and duplicate headers. Tool sections have one toolbar; complete-copy and the raw record stay exact. Multiple/unknown inputs retain context and the existing bounded code reader. Result previews remove terminal controls, including paired SGR fragments from sanitized terminal output; raw/JSON data stays unchanged. Local file URIs are displayed as paths, without using them to grant access.

Echo confirmation uses the same recent-message window that captured its send baseline. Loading earlier history cannot acknowledge a send. The confirmed source record's session/record identity supplies the presentation alias after history is merged.

Expanded tool results keep the complete recorded copy source and its label with the displayed snapshot. A paged reader shows its page number; Copy full Result still copies the whole original section, including bytes omitted from the readable preview.

### Conversation appearance (2026-11-15)

Settings → Appearance controls the whole App, including Chat, HQ and shared conversation readers on phone and iPad. System follows the device; Light and Dark override it and persist using the existing preference. Open conversations update in place, retaining their messages, drafts, scroll and disclosures. There is no separate Chat preference. Compact and expanded composer keyboards use that same effective appearance. Markdown, code readers, tool details, sender/date marks, reply actions and participant sheets take colors from the same resolved palette. Actual terminal output, including an expanded Live screen, retains its host/terminal colors; its surrounding Chat controls follow App Appearance. Browser appearance remains its own existing preference.

Participant sheets keep unavailable message-time details separate from current process observations. A timestamp-less reply with a recorded raw agent and source session can still inspect strictly matching current processes. Unknown identity never borrows the radar's display name. Profile/process retries use a bordered accent button, visible loading feedback and a body-inclusive 15-second deadline; late responses cannot replace the current read.
