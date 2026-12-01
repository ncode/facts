## Why

A 1,024-row typed view allocated 1.69 MB. Legacy text allocated 1.80 MB and spent roughly half its allocated bytes in regular-expression replacement.

## What Changes

Typed decode and legacy rendering will preserve isolation and existing output for large structured facts while reducing avoidable normalization or text rewriting.

## Capabilities

### Modified Capabilities

- `facts-library-api` covers lower allocation cost for large structured views.

## Impact

Large typed views and legacy text exports. Keep existing public APIs and output contracts.
