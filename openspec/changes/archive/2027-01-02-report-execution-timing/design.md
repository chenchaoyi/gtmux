## Decisions

Use timestamps already present in the validated GitHub job responses. Retain bounded step durations and separate job creation, start, runner assignment and completion. A job with explicit missing assignment has no execution time, even when GitHub gives it a start timestamp. Created to start is a scheduling interval, which can include dependencies. Do not infer runner shortages from that interval. Do not copy runner IDs, names, logs or command lines.

Use a main CI elapsed span including earlier attempts and gaps, with a separate cumulative job time that can exceed elapsed time. Use attempt numbers to identify retries. Count carried successes once, in the original attempt. Compare with the previous start-to-end span only on matching definitions. Treat incomplete intervals as missing and distinguish a true zero. Show actual job and step links, including the longest measured step and the slowest measured iOS cases. Preserve all legacy evidence checks.

## Boundaries

Do not combine release snapshot jobs, local smoke runs or speculative estimates with main CI. No new network calls, credentials, gates or changes to billing or branch policy. Keep timing informational and additive for historical reports.

## Timeline and local evidence

Retain sanitized UTC event boundaries. Expand the timeline into job steps and allowlisted simulator checkpoints. Bind local UI results to the same source and distinguish explicit fallback after an unassigned job from an independent local run. A private replay may add the measured local lane without editing remotely published assets or changing pass counts. Mac fallback records the transition after the existing capacity guard and times its build separately. Missing transitions remain unknown. Display release jobs on their own scale so delivery time never inflates CI elapsed time.
