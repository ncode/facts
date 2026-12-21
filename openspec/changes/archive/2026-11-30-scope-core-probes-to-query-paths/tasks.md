## 1. Implementation and verification

- [x] 1.1 Cover literal, mixed, rooted wildcard, fallback, override, snapshot and cache behavior.
- [x] 1.2 Use query paths at the shared scheduler and reuse canonical scalar resolution.
- [x] 1.3 Compare output and timings on macOS and Linux, including the full discovery control.

## Results

Five paired native samples reduced macOS OS-name discovery from 245 ms to 4.85 ms and hostname discovery from 80.7 ms to 4.3 ms. Linux hostname fell from 61.4 ms to 2.08 ms and the rooted wildcard from 95.6 ms to 8.31 ms. The comparisons checked query output and stable full-inventory identity. Tests cover snapshot siblings and operator overrides.
