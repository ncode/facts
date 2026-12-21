## 1. Output policy

- [x] 1.1 Add the format option and constructor checks. Pin compatibility detection and static file behavior.
- [x] 1.2 Implement strict single-object decoding for both runners. Test valid, empty, malformed, non-object and trailing input, number normalization, nested nulls and rejected keys and values. Preserve silent malformed static JSON handling.
- [x] 1.3 Partition built-in filename and named caches by policy. Test both crossing directions, same-policy reuse in each mode, legacy entries, custom bypass and unchanged static caching.

## 2. Diagnostics

- [x] 2.1 Expose inspectable categories and safe causes. Test each category, including both cancellation orders and overflow followed by a parent deadline during cleanup.
- [x] 2.2 Verify partial snapshots, errors.Is, errors.As, concurrent isolation and sanitized errors and logs with synthetic markers in successful stderr, rejected keys, callback errors and environment values. Check exposed causes and unchanged CLI warnings.
- [x] 2.3 Document defaults, migration and cache implications. Add a runnable external-only JSON example with a collection budget and update CHANGELOG.md.
- [x] 2.4 Run gofmt, go test ./..., go vet ./..., go test -race . ./internal/engine ./internal/app and strict OpenSpec validation.
