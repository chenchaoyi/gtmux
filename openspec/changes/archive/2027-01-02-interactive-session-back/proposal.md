## Why
Returning from Chat or Terminal can switch pages only on release. Users need to see the destination before committing a back gesture.
## What Changes
Use native interactive navigation for supported iPhone session routes and track the reader during compact inline edge swipes. Preserve horizontal scrolling, editing and the live reader.
## Surfaces
- phone: native session back on iOS 26 and later, and interactive compact inline transitions on foldables.
- iPad: compact inline reader follows the left edge. Regular split stays put.
- terminal: the mobile Terminal tab shares session navigation. No remote PTY changes.
- menubar and Web: no native mobile navigation.
## Impact
Mobile navigation and tests only.
