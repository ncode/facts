## 1. Regression coverage and implementation

- [x] 1.1 Test forward and reverse inputs, fallback, cancellation and bypasses with injected lookups.
- [x] 1.2 Use a context-aware resolver seam and a bounded lookup budget. Pass only addresses to reverse lookup. Strip a trailing DNS root dot. Preserve the existing platform domain and resolver configuration fallback.

## 2. Delivery

- [x] 2.1 Update the changelog and applicable operator guidance. Validate the specification and run relevant Go checks.
