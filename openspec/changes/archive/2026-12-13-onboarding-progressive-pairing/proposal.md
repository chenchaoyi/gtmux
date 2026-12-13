# Progressive onboarding & pairing alignment

## Why

First-run pairing on mobile currently presents a dense all-in-one form with a full-screen QR modal, raw Unicode glyphs (`◉`, `‹`, `›`), no OS-specific setup instructions, and no way to switch language or appearance before pairing. Meanwhile, the macOS menu-bar app shows paired remote servers in its switcher once added via CLI or Web, but offers no native UI inside `Preferences -> Remote & Sharing` to add or remove remote hosts, and its pairing sheet still hints at the old `Pair -> Scan` flow.

A calm, progressive onboarding flow — starting with a focused Welcome Hero on first run, transitioning into a bottom-docked (phone portrait) or centered floating (iPad/landscape) connection sheet, offering an embedded rounded QR viewfinder alongside contextual macOS/Linux setup instructions, and supporting smart pasted-link detection plus optional custom host naming — makes pairing immediately approachable on iPhone, iPad, Android, and macOS while keeping all single-use enrollment, guest-scope, and Keychain retry guarantees intact.

## What changes

- **Mobile progressive onboarding & pairing (`mobileapp/`)**:
  - Pure flow & smart-link module (`src/pairing/onboardingFlow.ts`): step machine (`welcome` -> `choose` -> `qr` | `manual`), `initialOnboardingStep(firstRun)`, `stepBack(step, firstRun, showingGuide)`, `detectPastedLink(raw)` (recognizes owner `#c=`, `gtmux://`, pairing JSON, and guest `#code=` / `#g=` / `#t=` links), `canSubmitManual(host, token)`, and bilingual `SETUP_GUIDES` for macOS and Linux.
  - Vector stroke icons (`src/ui/OnboardingIcons.tsx`, `>= 16px`, `react-native-svg`) replacing bare Unicode controls.
  - Contextual OS guide (`src/screens/OnboardingSetupGuide.tsx`): compact `? Instructions for [macOS] [Linux]` footer toggling inline 1–2 step setup cards with 1-tap copy (`@react-native-clipboard/clipboard`) and copied feedback.
  - Embedded rounded camera viewfinder mode on `ScanScreen` (`embedded?: boolean`, `onSwitchManual?: () => void`) with inline camera-permission denial recovery while preserving non-embedded backwards compatibility.
  - Progressive `PairingScreen` & `ServersScreen` wiring: first run (`servers.length === 0`) opens Welcome Hero (`Get Started`, discoverable `View demo` / `查看演示`, quick Language/Appearance sheet); returning users adding another server open directly at Step 2 (`Connect to Host`); smart manual entry hides the token input when a complete pairing/share link is pasted, accepts an optional custom host display name, preserves empty-field validation and Keychain retry without re-redeeming single-use codes, and unwinds cleanly via Back button and Android hardware Back.
- **macOS remote host management & pairing alignment (`macapp/`)**:
  - `RemoteServersStore`: adds pure `makeAddRemoteBody(target:secret:name:)`, `addRemote(target:secret:name:) async`, and `removeRemote(id:) async` targeting local `gtmux serve` (`/api/remotes`) with local bearer auth (never storing remote tokens in the app).
  - `AddRemoteHostSheet`: native macOS sheet with smart pairing-link detection (hiding the code/token field when a complete `#c=` / `gtmux://` link is pasted), optional display name, inline macOS/Linux setup guide with copyable commands, and clear error feedback.
  - `Preferences` (`Remote & Sharing` tab): adds a `Remote hosts` section listing paired remotes with online indicator, remove confirmation, and `Add remote host…` sheet entry.
  - `PairingCodeContent`: updates mobile hint to `Get Started -> Pair via QR Code` / `开始连接 -> 扫码配对` (using `→`).

## Not in this change

- **Backend enrollment or remote proxy protocol changes**: `/api/enroll`, `/api/share`, and `/api/remotes` contracts remain unchanged.
- **Web or CLI pairing flow changes**: terminal `gtmux pair` / `gtmux remotes` and Web settings remain unchanged.

## Surfaces

- **Terminal / CLI**: unchanged. `gtmux pair` and `gtmux remotes` remain the underlying server-side pairing and remote-host CLI commands referenced by the new macOS/Linux setup guides.
- **macOS menu bar**: adds a `Remote hosts` list and native `AddRemoteHostSheet` in `Preferences -> Remote & Sharing` (consuming local `POST/DELETE /api/remotes`), and updates `PairingCodeContent`'s mobile hint to match the progressive mobile flow.
- **Phone (iPhone & Android)**: progressive onboarding from Welcome Hero (with discoverable demo entry and quick Language/Appearance controls) into a bottom-docked rounded sheet (`choose` -> `qr` embedded viewfinder or `manual` smart form) with contextual macOS/Linux setup instructions and Android hardware Back unwinding.
- **iPad**: same progressive onboarding and pairing code path, presenting Step 2 and Step 3 in a centered floating rounded card (`maxWidth: 440`) on wide/landscape viewports (`width >= 600 || height < 500`) with scrollable interior.
- **Web**: unchanged. Browser pairing and remote host settings already consume `/api/remotes` directly.
