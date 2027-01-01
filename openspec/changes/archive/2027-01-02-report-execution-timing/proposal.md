## Why

The release report puts a single elapsed time below the case list. Reviewers cannot see whether they waited for a runner, a test step or a retry.

## What Changes

Show main CI timing beside the verdict. Use the selected run and original producing attempts to explain waiting, slow steps, overlapping jobs and reruns. Keep release builds separate. Preserve the raw job links and omit machine details.

## Surfaces

- terminal: bilingual Markdown and machine-readable JSON in release assets.
- menubar: no native changes.
- phone: compact offline HTML with expandable details.
- iPad: the same report at intermediate widths.
- Web: desktop report with links to original jobs and steps.
