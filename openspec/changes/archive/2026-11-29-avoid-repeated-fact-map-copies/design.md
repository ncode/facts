## Context

Inserting thousands of dotted siblings into an inventory repeatedly clones the entire parent map. Profiling attributed more than 99 percent of the measured allocation to these copies.

## Goals

- Copy an imported map into the fact tree only when the builder first writes to that branch.
- Keep source maps immutable and preserve current collision and precedence rules.

## Decisions

Track map ownership within a single collection build using an internal map type. Newly created branches are already owned. Maps supplied as values are borrowed, and the first write copies the branch before mutation. Convert owned branches back to ordinary maps when publishing the tree.

## Verification

Test that shared-source maps remain untouched and that scalar collisions still reject insertion. Compare six samples per size from `BenchmarkCollectionDottedSiblings` under Go 1.26.5 on macOS arm64 with `-cpu=1`.

| Siblings | Before | After | Before allocated | After allocated |
|---|---:|---:|---:|---:|
| 1,024 | 5.38 ms | 0.252 ms | 33.4 MiB | 508 KiB |
| 4,096 | 101.6 ms | 1.15 ms | 536 MiB | 2.01 MiB |
