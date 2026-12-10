# Design: Modular Screenshot Engine, Natural Capture, Scrolling Capture & Agent CLI Parity

## 1. Module Architecture (`GtmuxScreenshot` + `internal/screenshot`)
- **macOS SwiftPM target `GtmuxScreenshot`** (`macapp/Sources/GtmuxScreenshot/`):
  - Pure, self-contained Swift library (depends only on Apple system frameworks: `AppKit`, `CoreGraphics`, `ScreenCaptureKit`, `Vision`, `CryptoKit`, `ApplicationServices`, `UniformTypeIdentifiers`). Zero dependency on `GtmuxBar` (`AgentStore`, `L10n`, `Theme`, `GtmuxCLI`).
  - `GtmuxBar` depends on `GtmuxScreenshot` and uses `@_exported import GtmuxScreenshot` in a single shim so all existing symbols remain source-compatible while screenshot logic stays cleanly isolated and independently testable in `GtmuxScreenshotTests`.
  - Clean submodules inside `Sources/GtmuxScreenshot/`:
    - `AnnotationDocument.swift` & `AnnotationRenderer.swift`: `AnnotationTool` (`select`, `arrow`, `line`, `rect`, `ellipse`, `highlight`, `text`, `counter`, `redact`, `mosaic`, `crop`), `AnnotationColor` (`red`, `orange`, `yellow`, `green`, `blue`, `ink`), `AnnotationWidth`, `ScreenshotDocument` (items, undoable add/remove/replace/move/restyle, undoable `cropRect`, next counter number, hit-testing), `AnnotationPreferences` (remembered color/width/privacy mode), and unified full-res renderer (including crop transform and device-pixel-rounded opaque `.redact`).
    - `ShareableContentCache.swift` & `CaptureFreeze.swift`: Low-latency `SCShareableContent` cache invalidated on screen parameter changes or cache miss; parallel `TaskGroup` multi-display `Freeze.make()`; SDR configuration helper.
    - `SelectionGeometry.swift`: Pure geometry & interaction state helpers — Auto window-vs-area drag threshold (`>= 6pt`), `Space`-pan while dragging, arrow-key `1pt` / `10pt` nudge, `D` self-timer state machine, `Tab` overlapping-window cycling.
    - `ScrollStitcher.swift`: Pure vertical downward image stitcher (`maxHeight` default `18_000`, `maxBytes` bounded): computes row signatures while excluding left/right scrollbar margins (`16px` or `6%`), matches vertical scroll displacement across frames, detects & deduplicates sticky top/bottom chrome, ignores elastic overscroll bounce, and composites final stitched `CGImage`.
    - `AutoScroller.swift` & `ScrollingCaptureEngine.swift`: Accessibility-gated (`AXIsProcessTrusted()`, never prompting) `CGEvent` vertical wheel driver with immediate user takeover (click/key/wheel) and reached-end auto-stop, paired with `SCStream` incremental frame capture feeding `ScrollStitcher`.
    - `SensitiveTextScanner.swift`: Clean-room secret & PII pattern/entropy/checksum detector (OpenAI/Anthropic/GitHub/GitLab/AWS/Stripe/Slack/Google/npm/HF/JWT/PEM keys, labeled secrets/passwords, high-entropy non-hex non-wordy tokens, emails, Chinese mobiles, Luhn cards, mainland IDs, IPv4) plus on-demand Apple Vision bounding-box mapper. Never runs at idle; never echoes raw secret text in agent responses.

## 2. Route-A Human Capture & Editor UX (`GtmuxBar`)
- **Hotkey launch (`ScreenshotController.swift`)**: Drops unconditional 250ms delay when no popover needs dismissal; excludes own windows via `SCContentFilter` and uses `ShareableContentCache` + parallel display freeze.
- **Selector (`ScreenshotSelector.swift`)**:
  - Defaults to **Auto** mode: hovering highlights the frontmost window under the pointer; clicking (< 6pt drag) captures that window cleanly; dragging (>= 6pt) transitions seamlessly into area + loupe selection and opens the editor immediately on mouse-up.
  - `Space` before drag toggles Auto ↔ Area-only; holding `Space` during drag pans the selection rect; arrow keys nudge `1pt` (`Shift` = `10pt`); `Tab` cycles overlapping windows; `D` starts a 3s/5s self-timer countdown; `S` (or subtle top mode pill `Capture | Scroll`) enters Scrolling Capture selection.
- **Scrolling Overlay (`ScreenshotScrollOverlay.swift`)**: Floating minimal control bar beside/below the chosen scroll region showing live stitched pixel height, `Auto Scroll` start/pause + `1×`/`1.5×`/`2×` speed (or clear manual-scroll hint when Accessibility is off), `Done` (opens directly into `ScreenshotEditor`), and `Cancel`.
- **Contextual Annotation Bar (`ScreenshotEditor.swift`, `ScreenshotCanvas.swift`)**:
  - Primary pill: `Select (V)`, `Arrow (A)`, `Line (L)`, `Rect (R)`, `Ellipse (O)`, `Highlight (H)`, `Text (T)`, `Counter (N)`, `Privacy (M)`, `Crop (C)`, `Undo`, `Redo`.
  - Contextual secondary pill right beneath/beside: adapts cleanly to active tool/selection (6 colors + 3 widths; Privacy toggles `Redact`/`Mosaic` + `Scan Secrets` / `Redact All`; Counter shows next `#N` stepper; Crop shows `Apply`/`Reset`/`Cancel`; Select with active mark shows live color/width + `Delete`).

## 3. Agent-Friendly CLI & Native Bridge Parity (`internal/screenshot` + `ScreenshotAgent*`)
- **`capabilities`**: Additively reports `"scroll_available": AXIsProcessTrusted() && recordingAllowed()`, `"redact_scan_available": true`, and `"operations": ["sources", "capture", "scroll", "import", "annotate", "redact-scan", "edit"]`. Never triggers TCC prompts.
- **`annotate`**: Backward-compatible `schema_version: 1` additions:
  - Colors: `red`, `orange`, `yellow`, `green`, `blue`, `ink` (legacy `red`/`yellow`/`blue` unchanged).
  - Mark types: existing `rect`, `ellipse`, `mosaic`, `redact`, `arrow`, `line`, `text`, plus `highlight` (rect), `counter` (`x`, `y`, `number` 1..99), and `crop` (`x`, `y`, `width`, `height`, at most one crop per spec applied cleanly with marks in source coordinates).
- **`scroll`**: `gtmux screenshot scroll --source-ref REF [--rect x,y,w,h --unit pt] [--max-height 18000] [--timeout 30s] --output FILE.png`.
  - Validates source authority before & after, checks `recordingAllowed()` and `AXIsProcessTrusted()` (refuses with `accessibility-required` if missing, never prompts), streams bounded vertical auto-scroll with `max_height` (`<= 24000`) and `--timeout` (`<= 30s`), publishes standard PNG + preview + `.capture.json` sidecar with `source_kind: "scroll"`.
- **`redact-scan`**: `gtmux screenshot redact-scan --capture FILE.capture.json`.
  - Sends the captured image FD over the existing Unix socket; runs `SensitiveTextScanner` via Vision on demand; returns `{"suggestions": [{"kind": "secret", "label": "Secret", "rect_image_px": [x,y,w,h], "rect_preview_px": [x,y,w,h]}]}` — strictly bounding boxes & categories, zero raw secret text.
