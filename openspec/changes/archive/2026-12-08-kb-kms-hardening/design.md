# Design: Knowledge Base KMS Hardening

## Key Decisions
1. **Vault custody & zero secret overwrite**:
   - `KnowledgeEntryFull` carries `VaultLocked bool` (`json:"vault_locked,omitempty"`). When `revealEntry` fails during `KnowledgeEntryWithReveal(id, true)`, return `Body: ""` and `VaultLocked: true` instead of putting placeholder prose into `Body`.
   - In `ApplyReview`, if the previous live entry has encrypted content (`HasEncryptedContent(prev)`), verify `loadVaultIdentity()` succeeds before writing so a locked host cannot overwrite or split-key an encrypted secret. For `op.Sensitive == true`, encrypt whenever `HasEncryptedContent(prev)`, `.vault.pub` exists, or `GTMUX_KB_KEY` is set.
   - `KnowledgeCarry` / `KnowledgePromote(carryNow=true)` refuse entries with encrypted content so secrets are never written empty or leaked plaintext into `LOCAL.md`.
   - `handleHQKnowledgeEntry` and `handleHQKnowledgeHistory` set `Cache-Control: no-store`.
2. **Folded revision consistency & cache coherence**:
   - `KnowledgeHistory` replays `ops` incrementally to compute folded `entryRevision` for each lineage revision (matching `entry.revision` on the live row), computes lineage sensitivity across every op touching `lineageIDs` (including `knowledgeOpSensitive`), and sets `Current` only when the entry is still live.
   - `loadIndexCache` and `Lint` record pre-read file stamps and only store into cache if post-read stamps still match; every ledger/candidate mutation calls `invalidateIndexCache()`.
3. **Bilingual editing without silent language clobbering**:
   - On Web, macOS, and Mobile, language toggles switch to the *other* half relative to the currently displayed language (`currentLang === entry.lang ? entry.alt_lang : entry.lang`).
   - When opening `Edit` on an entry with an alternate half, the editor detects whether the user is viewing the primary or alternate half and lets them switch halves (`Primary` vs `Alternate`), submitting `alt_lang`/`alt_title`/`alt_body` when editing the alternate half while preserving the primary half verbatim.
4. **Cross-surface state invariants**:
   - macOS requires loaded entry detail before enabling Edit, supports `loadEntryDetail(..., force: true)` after revise, and resets `showHistory` on entry change.
   - Web fixes `Sync` guard (`act.op !== 'sync' && !act.id`), keeps `actionNotice` across post-mutation reloads, syncs inline form drafts into state, and clears editor/history on entry switch.
   - Mobile aligns `KnowledgeHealth` & `hqKnowledgeCapture`, snapshots `editBaseRevision`, memoizes `loadHistory`/`searchEntries` in `HQScreen`, preserves `reveal: false` on masked sensitive retries/acts, and surfaces captured notes on empty bases and in Inbox.
