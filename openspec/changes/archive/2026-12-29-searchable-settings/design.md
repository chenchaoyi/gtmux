## Context
Four Mac tabs aggregate multiple unrelated sections. The shared tablet view displays an entire list.
## Goals / Non-Goals
Search local visible groups by title or common settings. Keep server permissions, modals and preferences unchanged.
## Decisions
Use neutral icons, a stable selected state, one detail column and a persistent search field. Size the desktop window to its screen. React Native measures the actual container. Hide unavailable destinations before filtering.
## Risks / Trade-offs
Localized search terms can drift. Exercise both languages, selection recovery, guest visibility and resizing. Never index credentials.
