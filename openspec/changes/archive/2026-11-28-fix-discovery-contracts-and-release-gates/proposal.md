## Why

The repository review found that disabled sources can still run, a stalled mount probe can hold up discovery, and some fact values change between resolution and output. Named cache hits still incur resolver work, narrow queries collect unrelated facts, and the release workflow can attach artifacts before the native checks pass for the release commit.

## What Changes

- Enforce disable rules before evaluating a matching external file or a registered resolver whose fact is fully disabled.
- Bound mount capacity probes so slow filesystems cannot hold up unrelated facts or prevent cancellation.
- Preserve an explicitly resolved nil when its definition wins precedence.
- Preserve empty collections, nested null values, and array positions in YAML and HOCON. Preserve YAML keys that would otherwise be reinterpreted as dates or numbers.
- **BREAKING** Make `facts.As` reject explicit null for incompatible targets and return exact numbers as `json.Number` in dynamically decoded interface values.
- **BREAKING** Let a fresh, source-compatible named cache entry skip an eligible probe. Preserve the types of cacheable values across cold and warm discovery.
- Scope core probes to the requested facts and their dependencies when the query can be planned safely.
- Require native validation for the exact release commit before attaching archives and checksums or updating the package tap.

## Capabilities

### New Capabilities

### Modified Capabilities

- `fact-disable-controls` covers source matching and registered-resolver gating.
- `facts-library-api` covers nil precedence, exact generic decoding, named cache reuse, and query-scoped core work.
- `go-port-framework-parity` covers collection and scalar fidelity in machine formats.
- `go-port-supported-platform-facts` covers cancellable, bounded mount capacity collection.
- `go-port-distribution-and-cutover` covers native checks on the release commit before artifact publication.

## Impact

The change affects discovery planning, probe execution, the persistent cache encoding, Snapshot lookup and generic decode, YAML and HOCON formatting, and release CI. The implementation will document the Go API behavior changes, cache migration, and the release verification flow.
