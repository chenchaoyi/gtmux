## Why
Agents should discover HQ and coordinate without searching the repository, inheriting another session's permissions or permanently editing shared instructions.

## What Changes
Ship explicit discovery, a portable skill, local stdio tools, and selective removal. Make an installation inspectable before changing files. Keep network access and destructive data removal separate.

## Surfaces
- terminal: context, stdio tools and opt-in skill management
- menubar: existing app removal retained, graphical component selection deferred
- phone: no additional remote access
- iPad: same connection policy as phone
- Web: no new browser routes
