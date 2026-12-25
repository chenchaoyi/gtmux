## Why
Frame changes can leave the header folded when a keyboard floats. Delivery retries can lose the upload receipt and signed package verification can miss the nested APK digest.

## What Changes
Keep chrome and dock visibility consistent, verify package metadata before installation or publication, preserve retry inputs, correct platform guidance and remove superseded internal wrappers.

## Surfaces
- terminal retains its entry points, menubar and mobile show proportional usage bars
- phone and iPad use docked keyboard visibility for conversation chrome
- Android and iOS maintainers retain original package identity through retries
- Web remains unchanged
