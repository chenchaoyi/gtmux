## 1. Video selection
- [x] 1.1 Add a bilingual video action, validated staging, and stale callback protection.
- [x] 1.2 Isolate iOS movie copies and handle provider errors.
- [x] 1.3 Add regression coverage for selection, delivery, recovery, and native handoff.
- [x] 1.4 Update both languages of mobile guidance and permission descriptions.

## Acceptance
- Automated coverage includes draft isolation, attachment order, cancellation, the size limit, errors, retry and the iOS menu entry. Run the device journeys separately from Jest.
- Mobile checks passed locally. Both iOS picker files compiled against the simulator SDK. The copy logic was checked independently with Foundation. iOS Photos interaction still needs a simulator or device.
- An agent on a host with FFmpeg and ffprobe identified the duration and color order in a synthetic recording from its file path. This check covers local tools only.
