## ADDED Requirements

### Requirement: Bilingual documentation pair coverage across store and mobile docs

`scripts/check-design.sh` SHALL verify `.md` and `.zh.md` pair completeness across `docs/appstore/` (exempting single-file bilingual `docs/appstore/privacy-policy.md`), `docs/android/`, `mobileapp/ANDROID.md`, and `mobileapp/DISTRIBUTION.md` in addition to root, `docs/`, `docs/guides/`, `docs/design/`, `docs/test/`, `docs/testing/`, and `relay/` documentation pairs.

#### Scenario: A bilingual mobile or store operational document is added without its translation twin

- **WHEN** a new Markdown document is added under `docs/appstore/`, `docs/android/`, or `mobileapp/{ANDROID,DISTRIBUTION}.md` without its corresponding `.zh.md` or `.md` twin
- **THEN** `scripts/check-design.sh` fails and names the missing counterpart
