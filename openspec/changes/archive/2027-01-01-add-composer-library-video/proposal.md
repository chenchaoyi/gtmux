## Why
A screen recording currently has to leave Photos and go through Files before it can accompany a bug report.

## What Changes
Add an explicit Video action beside Photo Library. Read one clip into the current draft and send its host path using the existing file protocol. Preserve photo markup, file and camera behavior.

## Capabilities
- Modified: mobile-app

## Surfaces
- Terminal: existing file path handoff. No CLI flags or model invocations.
- macOS menubar: no changes to Mac capture or uploads.
- Mobile phone: iOS and Android use the shared composer in chat, terminal and HQ.
- iPad: the same scrollable action sheet, including split windows.
- Web: existing file uploads are unchanged.

## Impact
Mobile composer, iOS picker patch, localization, tests and guides. No new server route, cloud processing or permissions.
