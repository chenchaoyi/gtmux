## 1. Test Design & Planning
- [x] 1.1 Create and seal `docs/test/designs/onboarding-progressive-pairing.json` covering `ONB-001`..`ONB-005`
- [x] 1.2 Validate OpenSpec change strictly (`openspec validate onboarding-progressive-pairing --strict`) and commit design before implementation

## 2. Mobile Progressive Onboarding & Pairing
- [ ] 2.1 Implement pure flow, smart-link detection, and bilingual OS setup guides in `mobileapp/src/pairing/onboardingFlow.ts`
- [ ] 2.2 Implement vector stroke icon set in `mobileapp/src/ui/OnboardingIcons.tsx`
- [ ] 2.3 Implement contextual `OnboardingSetupGuide.tsx` and embedded viewfinder mode in `ScanScreen.tsx`
- [ ] 2.4 Add new `TestIds.pairing.*` identifiers and bilingual strings in `mobileapp/src/i18n/index.ts`
- [ ] 2.5 Redesign `PairingScreen.tsx` (Welcome Hero, responsive sheet/card, Choose, QR, Smart Manual, Quick Prefs, Android hardware Back) and pass `firstRun={servers.length === 0}` from `ServersScreen.tsx`
- [ ] 2.6 Update existing unit tests (`PairingScreen.empty/repeat/sharecode.test.tsx`), E2E scripts (`smoke.test.ts`, `e2e/android/run.cjs`), and add `onboardingFlow.test.ts` + `OnboardingFlow.test.tsx`

## 3. macOS Remote Host Management & Pairing Alignment
- [ ] 3.1 Extend `RemoteServersStore.swift` with `makeAddRemoteBody`, `addRemote`, and `removeRemote`
- [ ] 3.2 Implement `AddRemoteHostSheet.swift` with smart link detection, optional name, and `macOS`/`Linux` copyable setup guide
- [ ] 3.3 Add `Remote hosts` section to `Preferences.swift` (`Remote & Sharing`) and update `PairingCodeContent.swift` mobile hint
- [ ] 3.4 Add `macapp/Tests/GtmuxBarTests/AddRemoteHostTests.swift`

## 4. Verification & Archive
- [ ] 4.1 Map selectors in `docs/test/implementations.json`, refresh test index, and run all mobile, macOS, Go, comment-language, design, and PR-history checks
- [ ] 4.2 Archive OpenSpec change (`openspec archive onboarding-progressive-pairing --yes`)
