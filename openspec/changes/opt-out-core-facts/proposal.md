## Why

An embedded inventory application may refresh registered or external facts frequently. Unfiltered discovery and queries such as `app.*` can trigger full core planning on every refresh.

## What Changes

Add `WithoutCoreFacts()` to skip all core resolvers for an engine. Keep existing defaults and query semantics.

## Capabilities

### New Capabilities

### Modified Capabilities

- `facts-library-api` gains a core opt-out that also applies to system defaults.

## Impact

Only library construction and discovery change. The CLI and external loader keep their current behavior.
