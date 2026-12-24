## Decisions
Use an inset, leading-aligned panel with a contextual vector icon, headline, short explanation and wrapping controls. Bound width, allow scrolling and keep touch targets at least 44 points. Keep dark and light contrast through existing palette tokens. Preserve current loading, permission, cached data and retry rules. Never infer a network outage from an unknown read error. No diagnostic string is promoted into a heading.

## Trade-offs
Inline readers use less padding than full pages. Native menu bar windows keep native sizing. Only controls with a real action appear.
