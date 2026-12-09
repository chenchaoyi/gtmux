# Tasks: inline-slash-popover

- [x] Validate OpenSpec proposal, design, and delta spec (`openspec validate inline-slash-popover --strict`)
- [x] Seal reviewed test design record (`docs/test/designs/inline-slash-popover.json`) before writing test code
- [x] Implement inline `/` and `$` autocomplete popover with keyboard navigation in Web (`internal/server/web/app.js`, `internal/server/web/style.css`)
- [x] Implement shared pure trigger/filter helper and inline popover in Mobile (`mobileapp/src/ui/slashPopover.ts`, `mobileapp/src/ui/Composer.tsx`)
- [x] Add unit tests in `internal/server/web/app.test.cjs` and `mobileapp/src/ui/Composer.commands.test.tsx` covering `ISP-001`–`ISP-003`
- [x] Run Web (`node --test`), Mobile (`npm run check`), Go (`go test -race`, `CGO_ENABLED=0 go build`), `test_design.py`, and `./scripts/check-design.sh`
- [x] Archive OpenSpec change (`openspec archive inline-slash-popover --yes`) and verify PR commit history
