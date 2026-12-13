## Tasks

- [ ] Finalize open design decisions with user (hub `/api/remotes` vs phone-paired servers, quick switcher vs aggregated All-hosts view, battery/polling budget)
- [ ] Author `design.md` and delta specs under `specs/` and validate with `openspec validate mobile-multi-host-radar --strict`
- [ ] Seal test design in `docs/test/designs/mobile-multi-host-radar.json` before test code
- [ ] Implement multi-host switcher/aggregation model and Radar UI across iPhone, iPad, and Android
- [ ] Add unit and E2E tests verifying server isolation, guest-scope restriction, and zero stale draft/cache bleed on switch
