## 1. Disable enforcement

- [x] 1.1 Add fake-loader coverage for a mixed-case external basename under each disable input. Verify the disabled source is unopened and unexecuted with both cold and warm filename caches, and that `--no-block` restores eligibility.
- [x] 1.2 Add public registered-resolver tests for direct, group, ancestor, and descendant disables. Assert callback counts, visible results, and cache behavior.
- [x] 1.3 Apply filename case folding and gate fully disabled registered resolvers before evaluation. Re-run the disable and ambient-diagnostic contracts.

## 2. Mount probe cancellation

- [x] 2.1 Add injected tests for an unavailable capacity measurement, cancellation during a pending measurement, and repeated concurrent discoveries. Assert known mount identity, partial results, and the bound on outstanding work.
- [x] 2.2 Add bounded capacity collection through Session for Linux, macOS/Darwin, and FreeBSD. Retain successful byte calculations and omit measurements that exceeded the budget.
- [x] 2.3 Validate existing mount sizing and 32-bit BSD fixtures. Run native Linux, macOS, and FreeBSD mount smoke checks and update schema conditionality if capacity fields can be absent.

## 3. Nil precedence

- [x] 3.1 Add public Snapshot and CLI fixtures for a successful nil above a non-nil value or structured parent. Check full and targeted discovery, typed lookup, dotted modes, and strict CLI output.
- [x] 3.2 Select winners before dropping absent values, retain resolved nil in the Snapshot, and carry presence through CLI projection. Re-run established non-nil precedence and collision cases.

## 4. Machine output

- [x] 4.1 Add full, single-query, and multi-query fixtures for empty maps and lists, ordinary nested nulls, masked array positions, and YAML keys that resemble other scalar types.
- [x] 4.2 Correct YAML and HOCON rendering. Verify parseable output and round-tripped collection types, keys, and array indexes alongside existing missing-query, strict-mode, and formatter fixtures.

## 5. Generic decode

- [x] 5.1 Cover top-level and nested explicit nulls, missing optional fields, custom decoders, and exact signed and unsigned values in concrete and dynamic destinations through the public API.
- [x] 5.2 Add null compatibility checks and exact dynamic number decoding to `facts.As`. Verify existing field tags, range errors, and cyclic-value errors.

## 6. Named cache reuse and fidelity

- [x] 6.1 Add cache tests for resolver call counts before and after expiry, a failing refresh, a change in higher-priority sources, and consistent cold and warm nested Go types.
- [x] 6.2 Reuse a fresh named entry before evaluating a proven eligible winner. Keep resolution for sources that must be evaluated to establish their eligibility, and verify disable, namespace, and filename TTL precedence.
- [x] 6.3 Version the named value encoding, keep atomic writes and independent member expiry, and verify older entries are rebuilt and unsupported values remain discoverable.

## 7. Scoped core discovery

- [x] 7.1 Add injected probe-count tests for `os.name`, multi-root queries, shared contributors, and ambiguous matches. Compare selected results with full discovery in both dotted modes and with cancellation, disables, and `--no-block`.
- [x] 7.2 Plan core work from descriptor outputs and shared dependencies. Keep required contributors to a selected root and defer setup that has no selected consumer.
- [x] 7.3 Measure the narrow-query change using probe counts and the repo's scoped benchmark workflow, and verify unqueried discovery still covers all applicable fact categories.

## 8. Release commit verification

- [x] 8.1 Reuse the native test jobs from the release workflow and pass the resolved commit SHA to both validation and artifact building.
- [x] 8.2 Gate archive and checksum publication on the native jobs, and gate tap updates on successful publication. Validate success and failure, cancelled, skipped, missing, and different-commit cases with workflow fixtures or a dry run.
- [x] 8.3 Document how to rerun the release validation and verify that the artifact matrix and version metadata still match the published contract.

## 9. Documentation and verification

- [x] 9.1 Record the compatibility decisions in an ADR, update Go API and operator docs, and add changelog entries for user-visible changes.
- [x] 9.2 Run `go test ./...`, `go vet ./...`, `go test -race . ./internal/engine ./internal/app`, `make build`, and strict OpenSpec validation.
- [x] 9.3 Run the repository's required review on the privacy-screened implementation diff and address confirmed findings. Record review exclusions and native validation coverage.
