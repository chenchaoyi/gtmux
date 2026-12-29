## Context
A static catalogue includes expressions, aliases, parameterized cases and manual diagnostics. One runner record cannot establish that multiple distinct tests ran.

## Goals / Non-Goals
Keep the original history and required checks. Never send a real message or operate a personal device for a fixture.

## Decisions
Bind exact matches to test identities and the selected revision. Preserve the immutable legacy fingerprint. Separate auxiliary and retired declarations, links to related results, checks outside the release matrix, and missing execution. Show links without duplicating passes. Run previously unexported checks using the same trusted CI environment and verified artifacts.

## Risks / Trade-offs
Dynamic declarations may lack unambiguous execution identities. Keep the limitation visible instead of inferring success from a job or parent test. Reject missing evidence for newly required cases.
