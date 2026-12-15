## Context

Localized group labels omit the English word enabled. Misclassification also prevents collection of privileged SSH inventory.

## Goals / Non-Goals

Windows SHALL determine administrative privilege from enabled membership of the built-in Administrators SID independently of display language. Keep existing fact names and output shapes.

## Decisions

Use the Windows token membership API for the effective token. Keep the identity user probe and share privilege determination with SSH. Expose a test seam for platform-independent fixtures.

## Risks / Trade-offs

Deny-only membership cannot grant privilege. Treat a failed membership check as unknown and preserve conservative SSH gating.

## Verification

Exercise enabled, filtered and unavailable membership results and compile Windows binaries.
