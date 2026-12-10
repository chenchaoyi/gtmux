## ADDED Requirements

### Requirement: Extended agent annotation primitives and on-demand secret redaction scanning
The screenshot CLI and native bridge SHALL accept `highlight`, `counter` (`1..99`), an optional `crop` rect, and six curated colors (`red`, `orange`, `yellow`, `green`, `blue`, `ink`) in `annotate`. It SHALL also expose `redact-scan` returning only structured bounding boxes and categories (never raw secret text).

#### Scenario: Agent scans secrets and applies counter, highlight, crop, and redact marks
- **WHEN** an agent runs `gtmux screenshot redact-scan --capture FILE.capture.json` followed by `gtmux screenshot annotate` using `redact`, `highlight`, `counter`, and `crop`
- **THEN** `redact-scan` returns bounding boxes and categories without raw secret text
- **AND** `annotate` renders the cropped derived image with opaque pixel-aligned redactions, translucent highlights, and numbered callout badges

### Requirement: Bounded agent-invokable vertical scrolling capture
The screenshot CLI and native bridge SHALL expose `gtmux screenshot scroll` backed by the shared modular scrolling engine, revalidating source authority, enforcing height/timeout bounds, and reporting `scroll_available` in `capabilities`. Without Accessibility permission, `scroll` SHALL refuse with `accessibility-required` without prompting.

#### Scenario: Agent requests scrolling capture without Accessibility permission
- **WHEN** an agent invokes `gtmux screenshot scroll` on a host where Accessibility permission is not granted
- **THEN** the system refuses with error code `accessibility-required`
- **AND** opens no permission prompt and publishes no partial artifact
