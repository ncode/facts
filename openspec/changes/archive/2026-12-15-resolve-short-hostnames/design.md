## Context

Passing a short name to reverse DNS fails before the resolver can consult its records. Search suffixes alone can give the wrong domain.

## Goals / Non-Goals

For short Unix hostnames Facts SHALL resolve addresses before reverse lookup and honor discovery cancellation throughout. Keep existing fact names and output shapes.

## Decisions

Use a context-aware resolver seam and a bounded lookup budget. Pass only addresses to reverse lookup. Strip a trailing DNS root dot. Preserve the existing platform domain and resolver configuration fallback.

## Risks / Trade-offs

Skip empty and qualified names and retain platform-specific Windows and Plan 9 handling. A DNS failure must not discard the short hostname.

## Verification

Test forward and reverse inputs, fallback, cancellation and bypasses with injected lookups.
