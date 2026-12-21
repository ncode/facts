## 1. Implementation and verification

- [x] 1.1 Exercise ordinary and mixed rows, marshaler isolation, and legacy delimiter edge cases.
- [x] 1.2 Simplify measured transformations and retain compatibility fallbacks.
- [x] 1.3 Compare repeated large-row benchmarks and run public decode and CLI formatting tests.

## Results

Across six samples of 1,024 rows, median typed decode fell from 1.15 ms to 0.88 ms and allocated bytes fell from 1.69 MB to 1.21 MB. Legacy rendering fell from 2.54 ms to 1.07 ms and from 1.81 MB to 1.14 MB. Compatibility tests exercise mixed-key normalization, mutating custom marshalers and greedy legacy key formatting.
