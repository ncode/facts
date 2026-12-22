## 1. Selection

- [x] 1.1 Pin default eligibility, ordering, recursion guards, overrides and CLI failure behavior using fixtures.
- [x] 1.2 Separate enumeration from loading for opt-in selection. Validate the complete selection before any cache lookup or execution.
- [x] 1.3 Test zero, one, multiple, duplicate, reordered, rejected and invalid selections across directories with a recording runner. Include callback edits, stale IDs, disabled versus empty loading, cancellation during selection, enumeration failures and warm caches.

## 2. Execution

- [x] 2.1 Define callback ownership, cancellation and concurrency contracts. Test constructor validation and independent use of each option.
- [x] 2.2 Share bounded writers and decoding across runners. Test static files, PowerShell dispatch, inherited pipes, bounded cleanup, overflow, deadlines, parent cancellation and partial results.
- [x] 2.3 Verify repeated custom execution against warm filename and named entries, unchanged static caching, immutable snapshots, concurrent calls and source precedence through the public API.
- [x] 2.4 Add runnable exactly-one and custom process executor examples with bounded pipe draining, migration notes and a changelog entry.
- [x] 2.5 Run gofmt, go test ./..., go vet ./..., go test -race . ./internal/engine ./internal/app and strict OpenSpec validation.
