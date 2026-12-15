## Context

The trusted Windows directory can have different casing or live on a different drive. A fixed directory literal rejects valid environments.

## Goals / Non-Goals

Restore useful native regression coverage on Windows. No change to release targets or production resolution.

## Decisions

Compare both managed root variables to the trusted system lookup. Retain the unrelated variable and untrusted input checks.

## Risks / Trade-offs

Broad exemptions could hide regressions. Validate the specific platform branch on Windows and run the host suite for shared assertions.
