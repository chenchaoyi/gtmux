## ADDED Requirements

### Requirement: Knowledge index search matches plaintext entry bodies

`GET /api/hq/knowledge?q=<query>` SHALL match live entries whose metadata OR plaintext body (`body` / `alt_body`) contains all whitespace-separated case-insensitive query terms. Encrypted vault-locked entries SHALL NOT be decrypted during search.

#### Scenario: Body-only keyword query returns matching entry
- **WHEN** a live entry's title does not contain `reconcile-flag` but its body contains `reconcile-flag`
- **THEN** `GET /api/hq/knowledge?q=reconcile-flag` includes that entry in `entries`

### Requirement: Knowledge index exposes bounded pending candidate summaries

`KnowledgeIndexPayload` SHALL include an optional `candidate_items` array with up to 20 newest pending capture candidates (`key`, `topic`, `lesson`, `source`, `pane`, `at`), preserving compatibility with clients that read only `candidates.pending`.

#### Scenario: Pending candidate summaries ride on the index payload
- **WHEN** pending capture candidates exist in `.pending-distill.jsonl`
- **THEN** `KnowledgeIndexPayload.candidate_items` contains each pending candidate's key, topic, lesson, and timestamp

### Requirement: Mobile Knowledge list separates metadata badges and supports hits, filters, and topic search

The mobile Knowledge sheet SHALL separate fixed search/filter chrome with a bottom divider, render language tags (`ZH`/`EN`) in metadata instead of inline title brackets, omit default `HQ reference` boilerplate while displaying `×<hits>` when `hits >= 2`, humanize unknown kebab-case topic display names, and provide `Recent`/`Most used` sorting, filter chips, in-topic search, and debounced server-side body search.

#### Scenario: Operator browses and filters a large knowledge base
- **WHEN** the user switches to `Most used`, applies `Standing rules`, or searches inside a topic or entry body
- **THEN** the list updates with clean metadata badges, humanized topics, and matching entries

### Requirement: Mobile Knowledge closes the candidate write-up and HQ revision loop

The mobile Knowledge sheet SHALL let users expand pending captured notes (`candidate_items`) to prefill an HQ write-up request, toggle between original and translated text in the entry reader when both halves exist, and invoke `Ask HQ to revise` from the entry reader to prefill HQ chat with the entry ID.

#### Scenario: Operator asks HQ to write up pending notes or revise an entry
- **WHEN** the user taps a pending notes action or selects `Ask HQ to revise` on an entry
- **THEN** the sheet closes and prefills the HQ composer with a targeted prompt referencing the candidate or entry ID
