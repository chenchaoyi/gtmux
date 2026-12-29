## Why
An iPhone Store capture assertion currently schedules unrelated Android emulators and native builds. Those jobs cannot exercise the Apple Photos or Store capture scripts.

## What Changes
Narrow only proven edits of the two Store screenshot tests. Add targeted maintainer reruns against an existing verified simulator artifact.

## Surfaces
- terminal: CI planner explains the selected checks.
- menubar: unchanged.
- phone: iPhone Store capture verification only.
- iPad: iPad Store capture verification only.
- Web: unchanged.
