## Context

The formatter currently tries the standard encoder first and checks for a particular unsupported-type error before calling the shared key normalizer. The encoder can accept an interface-keyed map without detecting duplicate names. A successful marshal therefore cannot establish that the emitted object has unique keys.

## Goals

Enforce normalization on the chosen projection before any bytes reach stdout. Keep direct encoding efficient for ordinary inventories and preserve the existing diagnostic. Scope validation to the selected values so an unrelated invalid fact cannot prevent a scalar query.

## Decisions

Use the engine's existing mixed-key conversion and collision rules. Preserve scalar, null, map and sequence representations and leave source values intact. Exercise the failure and a successful sibling query through the public CLI boundary. Measure a valid mapping with distinct numeric and string keys, a fixed-size nested inventory and the existing small fixture. Keep projection construction outside the timing loop and hold fixture shape constant across revisions and Go versions.

## Risks and verification

Walking and copying every ordinary map may inflate allocation costs. Record repeated time, bytes and allocations per operation before and after the change on Go 1.26 and 1.27. Compare each toolchain to its own baseline. Keep collision assertions as correctness tests so rejecting data never appears as a speed improvement.

## Measurement results

Six 250 ms samples per fixture on macOS/arm64 compared the same benchmark code before and after the fix. For the 256-record fixture, copying every map first took 169 µs and 215 KiB/op on Go 1.26.5. A bounded walk checks ordinary YAML containers for mixed keys and delegates deep or cyclic inputs to the existing normalizer.

| Toolchain | Small inventory | 256 records | Valid mixed keys |
| --- | --- | --- | --- |
| Go 1.26.5 | 1.81 → 1.81 µs | 126 → 140 µs, 1,803 → 1,801 allocs/op | 1.77 → 1.12 µs |
| Go 1.27.4 | 1.39 → 1.40 µs | 63.6 → 73.3 µs, 9 → 7 allocs/op | 1.07 → 1.03 µs |

The ordinary 256-record case pays about 10–14 µs per render to check the selected containers. The additional traversal preserves the collision contract across toolchains without allocating a second inventory.
