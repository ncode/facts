## 1. Regression and implementation

- [x] 1.1 Reproduce the reported behavior and add focused regression coverage.
- [x] 1.2 Limit core discovery for unknown plain queries and record the user-visible behavior in the changelog.

## 2. Verification

- [x] 2.1 Check probe counters for missing, mixed and wildcard requests, verify public queries for non-core data and measure fresh CLI processes. Use a Windows host fixture to count probes and repeat the native Windows timing sample when available.
- [x] 2.2 Review the implementation, run relevant Go checks and validate the OpenSpec delta before archiving.
