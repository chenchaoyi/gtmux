# Design: UI, Copy, Accessibility & Documentation Polish

## Architecture & Key Decisions

1. **Cross-Platform Prompt Sheet on Mobile (`TextPromptModal.tsx`)**
   - React Native's `Alert.prompt` is implemented only on iOS. Rather than adding third-party native modules, a lightweight controlled `TextPromptModal` built on `Modal` + `KeyboardAvoidingView` + `Palette` tokens handles single-line text prompts (`ManageMacScreen` share-link label, `ServersScreen` server rename, `AccessHistoryControls` device-ID filter) identically on iOS, iPadOS, and Android.

2. **Non-Collapsing Accessibility Containers in Mobile Sheets**
   - Wrapping a modal card in `<Pressable onPress={() => {}}>` or `<TouchableOpacity activeOpacity={1}>` defaults to `accessible={true}` in React Native, merging all descendant buttons into one unlabeled or mislabeled element. Replacing inner tap-stoppers with `<View onStartShouldSetResponder={() => true}>` (matching `RowSheet.tsx`) preserves backdrop-tap dismissal while keeping every inner button individually focusable by VoiceOver and TalkBack.

3. **Flex-Stacked Single-Pane Web Terminal (`#pane`)**
   - `#bar` is already a flex sibling above `section#pane`, so `inset: 49px 0 0 0` on `#term` created a duplicate `49px` empty band and `bottom: 82px` collided with dynamic `.composer` heights (coarse-pointer key strip, multiline drafts, attachment strips). Making `#pane:not([hidden])` a `flex-direction: column` container with `#pinned`, `#term` (`flex: 1 1 auto; min-height: 0`), `#reply-bar`, `#pane-input`, and `#pane-ro` stacked in document flow eliminates hardcoded pixel offsets; a `ResizeObserver` on `#term` keeps `fit.fit()` synchronized whenever `#pinned` or `.composer` changes height.

4. **CLI Exit-Code & Help Invariants**
   - Every user-facing subcommand checks `-h` / `--help` before environment prerequisites (`tmux`, platform menu-bar availability), writes help text to `stdout`, and returns `0`.
   - Unknown flags, unknown subcommands, missing flag arguments, and unpaired destructive modifiers (`gtmux reap --for` without `--snooze`, `gtmux hq --export=` with empty path) write localized diagnostics to `stderr` and return `2` without mutating state.

5. **HQ Name & Design Gate Enforcement**
   - `internal/docs/hqname_test.go` extends its quote-aware string-literal scan to `.js` files under `internal/server/web` so retired HQ names (`中控`, `参谋长`, `CHIEF OF STAFF`, `the supervisor`) cannot reappear in Web UI literals.
   - `scripts/check-design.sh` evaluates single-line `Image(systemName: ...).font(.system(size: N))` chains on the opening line as well as continuation lines, and checks `.md`/`.zh.md` pairs across `docs/appstore/` (exempting single-file bilingual `privacy-policy.md`), `docs/android/`, `mobileapp/ANDROID.md`, and `mobileapp/DISTRIBUTION.md`.
