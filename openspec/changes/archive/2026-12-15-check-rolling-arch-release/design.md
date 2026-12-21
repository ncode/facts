## Context

Rolling Arch Linux has no numeric release. The CLI correctly returns null for the requested release, but acceptance rejects it.

## Goals / Non-Goals

Restore useful native regression coverage on Arch Linux. No change to release targets or production resolution.

## Decisions

Check key presence before allowing null only for os.release on Linux reporting Archlinux. Keep empty string and missing key failures.

## Risks / Trade-offs

Broad exemptions could hide regressions. Validate the specific platform branch on Arch Linux and run the host suite for shared assertions.
