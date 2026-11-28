## 1. Indexed disable and canonical query resolution

- [x] 1.1 Add a public library and CLI fixture that disables a field inside an array. Cover full and queried output, cold and warm caches, and cancellation after collection.
- [x] 1.2 Share path interpretation between pruning and lookup. Cover whole-element masking, equivalent index spellings, retained sibling indexes, and the distinction between a disabled slot and an ordinary null.
- [x] 1.3 Add regressions for a flat dotted key beside an external parent and for a flat key beside a nested value of the same spelling. Compare Tree, All, Value, As, and CLI single and multi-query output to the full result.
- [x] 1.4 Resolve queries from the visible fact view for the effective dotted mode. Run existing tests for exact-name precedence, force-dot, wildcard behavior, nil and missing values, collisions, and partial results.

## 2. Named cache isolation and freshness

- [x] 2.1 Add public API tests for sequential and concurrent independent engines, distinct namespaces, explicit sharing, and cache hits after source precedence changes. Include a CLI and library isolation regression.
- [x] 2.2 Add `WithCacheNamespace` and enforce compatible source provenance on named reads and writes. Preserve shared built-in caching and source-identified filename caching. Treat unscoped registered and external winners as ineligible for named persistence.
- [x] 2.3 Add regression tests that alternate two targeted queries in one group, refresh a single expired member, and publish sibling entries concurrently. Use controlled timestamps and assert that fresh siblings keep their original expiry.
- [x] 2.4 Persist atomically replaceable named entries with per-member freshness. Handle missing members independently, and rebuild valid-looking legacy records whose provenance is unknown. Test unsafe name handling and rejection of legacy cloud records that could contain credentials.
- [x] 2.5 Implement and document TTL precedence. Cover longest match, direct TTL on an equal match, and stable group-name ordering for a tie.

## 3. Filename cache value fidelity

- [x] 3.1 Add cold/warm public API tests for nested numbers from JSON, YAML, and executable facts. Include `1.0`, a signed integer beyond binary64 precision, and a supported unsigned boundary. Assert both Go types and exact values.
- [x] 3.2 Version the complete-source cache encoding and preserve numeric types, nonnumeric values, and source order. Cover earlier lossy entries, nested data, and filenames with identical basenames in distinct directories.

## 4. Cloud metadata transport

- [x] 4.1 Configure the shared metadata client to refuse redirects. Verify zero follow-up requests with local fixtures and check normal provider response validation and cancellation.
- [x] 4.2 Reuse a proxy-free transport with finite idle retention. Verify reuse across repeated requests and that idle connections close.

## 5. Section-aware configuration parsing

- [x] 5.1 Add parser and discovery regressions for config-like text inside a quoted value, an unrelated section with a supported key name, and bracket characters inside quoted paths.
- [x] 5.2 Read actual keys at their documented and compatibility-supported locations. Run the existing fixture corpus for repeated entries, ordering, aliases, comments, bare values, and malformed-file diagnostics.

## 6. BSD integer width and CI

- [x] 6.1 Add fixture cases for 3 GiB RAM, a 16 GiB GEOM disk and partition, and OpenBSD and NetBSD RAM, swap, and partition sizes above 2 GiB. Include checked block multiplication and capacity edge cases.
- [x] 6.2 Carry fixed-width values through parse, assembly, and formatting paths. Verify that native-size values keep their existing representation.
- [x] 6.3 Add a CI job that executes the sizing regressions in a 32-bit process. Verify the existing BSD ARM release cross-builds.

## 7. Documentation and verification

- [x] 7.1 Record the compatibility decisions in an ADR. Update the library cache option docs, operator configuration reference, and changelog with migration and observable behavior.
- [x] 7.2 Run `go test ./...`, `go vet ./...`, `go test -race . ./internal/engine ./internal/app`, and `make build`. Validate the proposal and its spec deltas in strict mode.
- [x] 7.3 Run the repository's required review on the privacy-screened implementation diff, address confirmed findings, and report review exclusions.
