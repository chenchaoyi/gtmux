---
title: Find and update a rule
description: Look up an instruction, edit a copy in Obsidian and send your changes to HQ for review.
order: 6
category: hq
---

**English** · [中文](knowledge-review.zh.md)

Before a release, you might want to check whether a previous decision still applies. Ask HQ:

> Find the access rules for this project’s release. Show me the source and anything I need to confirm before publishing.

## Look up a rule yourself

Replace `/path/to/project` with your project directory.

```sh
gtmux knowledge consult --query 'publish while preserving access policy' --action release --repo /path/to/project --budget 1200
```

Read the matching rules and their exceptions. If `missing_required` lists a rule, check it with HQ before proceeding.

## Edit a copy in Obsidian

1. From your project directory, export to a new, empty folder with `gtmux knowledge review export ./kb-vault`.
2. In Obsidian, open `kb-vault` as a vault. Edit the title or body of a note. Leave its generated properties unchanged.
3. Save the note and run the following commands from the same project directory.

```sh
gtmux knowledge review diff ./kb-vault > ./proposal.json
gtmux knowledge review check ./proposal.json
```

Review the changes in `proposal.json` and ask HQ to apply the ones you approve. The checks leave the live knowledge base untouched. Deleting a note from the folder does not delete the original rule.

## Handle a conflict or interruption

If a rule changed while you were editing, keep your draft. Export a fresh copy into another empty folder, compare the two versions and make a new proposal. To undo a change, propose restoring the old text against the current version.

If HQ paused a long review, ask it to check the saved run ID and continue from that point. Confirm any additional time or model budget before resuming.
