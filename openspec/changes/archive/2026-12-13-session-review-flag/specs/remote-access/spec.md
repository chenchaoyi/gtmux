# remote-access (delta)

## ADDED Requirements

### Requirement: Owner-only review flag mutation API and guest payload stripping

`gtmux serve` SHALL expose `POST /api/review-flag` for full-scope callers, accepting JSON `{"pane":"%N","action":"mark"|"clear"|"auto_clear"|"clear_all"}`, validating inputs, updating host review flags, and bumping SSE `agents` revisions without emitting alerts or pushes. Guest callers (`scopeGuest`) SHALL receive `403 Forbidden`, and guest `GET /api/agents` responses SHALL strip `needs_review`, `review_source`, and `review_at`.

#### Scenario: Owner mutation succeeds and guest access is blocked and stripped

- **WHEN** an owner or paired device posts `{"pane":"%12","action":"mark"}` to `/api/review-flag`
- **THEN** the server returns `200 {"ok":true}`, updates the host flag, and bumps the SSE `agents` revision without emitting alerts or pushes
- **AND** when a `scopeGuest` caller posts to `/api/review-flag`, the server returns `403 Forbidden`
- **AND** guest `GET /api/agents` responses never contain `needs_review`, `review_source`, or `review_at`
