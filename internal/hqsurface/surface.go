package hqsurface

// Surfacing tiers (hq-attention-system §2) — how an event maps onto the user-facing
// gate. They are DERIVED from the event's deterministic severity, not a second
// classifier: important → CRITICAL (surface), notable → NORMAL (surface, per the
// threshold), routine → QUIET (ledger only). HQ owns the actual print decision; this
// just names the tiers the threshold config and the ledger reason about.
const (
	SurfaceCritical = "critical"
	SurfaceNormal   = "normal"
	SurfaceQuiet    = "quiet"
)
