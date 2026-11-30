## Context

The collector selects exact-name winners before it assembles nested maps. The query projection lowercases the full path. Config parsing folds disable entries but leaves group names and members in their original case. The CLI version shortcut decides eligibility before checking environment facts.

## Goals / Non-Goals

- Make full and scoped discovery agree through the public Go API and CLI.
- Preserve the established output modes and same-priority structural collision behavior.

## Decisions

- Distinguish a container assembled from lower-priority children from a deliberately selected same-priority fact value during collection. Use source tier at the affected path.
- Prefer exact child segments and retain the existing lowercase fallback for canonical fact paths. Apply the same lookup interpretation to the query and its chosen value.
- Key group expansion and overrides by canonical names while preserving display spelling. Keep basename and indexed-disable behavior covered by the existing suite.
- Preserve nil at both registered-value normalization and the typed decoder’s wire conversion. Keep non-nil empty collections distinct.
- Use the external environment name matcher to decide whether a version shortcut is eligible. Preserve explicit source disables and the independent --version command.

## Risks / Trade-offs

- Preserve exact-key precedence when a flat fact and a nested path both match.
- Lowercase query aliases and existing format labels need regression tests as the internal lookup path changes.
