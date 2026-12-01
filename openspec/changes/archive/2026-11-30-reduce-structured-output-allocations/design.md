## Context

A 1,024-row typed view allocated 1.69 MB. Legacy text allocated 1.80 MB and spent roughly half its allocated bytes in regular-expression replacement.

## Decisions

Concentrate on the measured paths. Replace literal text transforms with equivalent string operations where byte-level equivalence is demonstrated. Reduce redundant graph normalization on the typed decode path for ordinary JSON data. Retain defensive copying before calling user code, Go custom marshaler behavior, duplicate-key rejection, exact numbers and array-length checks. Compare normalized and unusual inputs as controls.

## Verification

- Exercise ordinary and mixed rows, marshaler isolation, and legacy delimiter edge cases.
- Simplify measured transformations and retain compatibility fallbacks.
- Compare repeated large-row benchmarks and run public decode and CLI formatting tests.
