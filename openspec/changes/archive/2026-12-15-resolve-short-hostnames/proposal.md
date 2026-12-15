## Why

Passing a short name to reverse DNS fails before the resolver can consult its records. Search suffixes alone can give the wrong domain.

## What Changes

For short Unix hostnames Facts SHALL resolve addresses before reverse lookup and honor discovery cancellation throughout.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` gains a requirement for context-aware hostname resolution.

## Impact

Skip empty and qualified names and retain platform-specific Windows and Plan 9 handling. A DNS failure must not discard the short hostname.
