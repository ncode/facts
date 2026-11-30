## Why

Facts can return a disabled array field or a value cached by a different library engine. The follow-up audit also found incorrect 32-bit BSD sizes, permissive metadata redirects, and inconsistencies in configuration, query, and cache behavior.

## What Changes

1. Apply disable rules to indexed fields and elements through the same paths used for lookup.
2. **BREAKING** Require an explicit library cache namespace for persistent fact-name caching of registered and external values. Isolate those values from the shared CLI cache and from other namespaces.
3. Carry fixed-width byte counts through BSD memory, swap, disk, and partition collection. Execute regression fixtures with 32-bit integers in CI.
4. Reject cloud metadata redirects and bound the lifetime of idle metadata connections.
5. Recognize config options only at supported key locations, with quoted values and unknown sections treated as data.
6. Use the visible canonical fact for exact and dotted queries. Keep a flat fact reachable when the full result displays it.
7. Preserve independent freshness for members of named cache groups and make overlapping TTL selection deterministic.
8. Preserve normalized numeric types on external filename cache hits, including numbers inside nested values.

## Capabilities

### New Capabilities

### Modified Capabilities

- `fact-disable-controls` covers indexed pruning and explicit lookup of disabled paths.
- `facts-library-api` covers cache namespaces and exact lookup of visible facts.
- `go-port-supported-platform-facts` covers metadata transport and 32-bit BSD byte counts.
- `go-port-framework-parity` covers the config subset, named cache group freshness, and filename-cache value fidelity.

## Impact

The change affects the shared engine, the library's cache options, operator config parsing, cloud metadata collection, and BSD fact assembly. The persistent cache format gains source provenance and freshness per member. Earlier entries that cannot establish provenance will be rebuilt on demand. The implementation includes migration notes, a compatibility ADR, and regression coverage through both library and CLI entry points.
