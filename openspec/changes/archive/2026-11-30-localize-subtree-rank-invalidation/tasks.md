## 1. Implementation and verification

- [x] 1.1 Add a checked replacement benchmark and cover subsequent writes and sibling preservation.
- [x] 1.2 Localize rank invalidation in the shared collection path.
- [x] 1.3 Compare repeated replacement and disjoint benchmarks and run the collection and public contract tests.

## Results

Five repeated measurements reduced 4,096 parent replacements from 385 ms to 3.42 ms. The 4,096 disjoint-sibling control stayed near 1 ms. Public discovery and collection contract tests passed.
