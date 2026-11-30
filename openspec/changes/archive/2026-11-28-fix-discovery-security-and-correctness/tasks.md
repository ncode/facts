## 1. Exclude EC2 credentials

- [x] 1.1 Add a synthetic metadata listing with both credential categories and safe siblings. Assert that the server receives zero requests for the excluded branches and that inventory views and diagnostics omit their values.
- [x] 1.2 Exclude both branch roots before traversal. Seed a fresh legacy cache group with synthetic EC2 metadata and verify full and queried discovery refresh or discard it safely, including when the group has other facts.
- [x] 1.3 Record the security exception to output compatibility in an ADR and document the impact on older inventories.

## 2. Filter partial discoveries

- [x] 2.1 Cover cancellation after external loading and during registered resolution. Assert query scope, disabled descendants, joined errors, retained eligible siblings, and absence of partial cache writes.
- [x] 2.2 Apply filtering and projection on every snapshot-returning discovery path that has collected values. Use the shared ancestor matcher for flat dotted names and exercise the equivalent CLI disable case.

## 3. Resolve structured precedence consistently

- [x] 3.1 Exercise competing maps through full and queried CLI output, Tree, All, Value, and As. Include a key present only in the losing map and a warm-cache case.
- [x] 3.2 Apply one winning record per identical name. Run existing scalar/dotted collision, force-dot, wildcard, resolved-nil, and diagnostics tests.

## 4. Preserve cached integers

- [x] 4.1 Add cold/warm round trips for nested and scalar integers around the binary64 precision limit and at signed and unsigned 64-bit boundaries, plus a fractional control and an existing-format cache fixture.
- [x] 4.2 Read cache values without float conversion of integer tokens. Verify CLI JSON digits, typed decoding, version validation, and corrupt-cache fallback.

## 5. Bound subprocess waiting

- [x] 5.1 Use a short-lived test helper that holds an inherited pipe past direct-child exit or cancellation. Cover external executables and core commands, caller deadlines, and normal output completion.
- [x] 5.2 Set the finite drain grace on both command paths. Assert bounded return, existing error propagation, and output-size handling.

## 6. Honor external filename TTLs

- [x] 6.1 Add fixtures for data and executable sources with multiple keys. Query different keys on successive discoveries and count source reads or executions across hits and expiry.
- [x] 6.2 Consult the source cache before reading or executing an eligible file. Preserve origin, completeness, disable policy, external precedence, and atomic replacement.
- [x] 6.3 Test same-basename sources, changed disable rules, disabled caching, recursion guards, corrupt or legacy entries, and failed refreshes through the normal loader. Verify compatible behavior for ordinary named fact caches.

## 7. Handle registered value cycles

- [x] 7.1 Exercise map and slice cycles, a shared acyclic child, a pointer cycle, and null-byte validation through WithFact and Discover. Use bounded isolated regression tests for cases that could terminate the test process.
- [x] 7.2 Track references during normalization and validation. Verify Tree, All, and Value return independent copies that preserve cycles.
- [x] 7.3 Guard JSON preparation in As. Check the zero result and error on cyclic decode, successful decode for shared acyclic data, and a recoverable cache-write error when caching a cyclic value.

## 8. Correct 32-bit mount sizes

- [x] 8.1 Add an injected 16 GiB mount fixture with separate assertions for raw byte counts, human-readable fields, and capacity. Cover a true arithmetic overflow and existing reserved-block behavior.
- [x] 8.2 Widen block arithmetic, mount storage, and formatter inputs. Check every producer of the shared mount record and its byte units.
- [x] 8.3 Run the architecture-independent fixture on a 32-bit test runtime and cross-build the FreeBSD ARM target to verify its native syscall adapter.

## 9. Release verification

- [x] 9.1 Update CHANGELOG.md with the security exclusion and observable corrections. Check the fact descriptions for any documentation that promises an unrestricted EC2 metadata tree.
- [x] 9.2 Format changed Go files, run `go test ./...`, `go vet ./...`, `go test -race . ./internal/engine ./internal/app`, and `make build`. Validate this change with strict OpenSpec checks.
- [x] 9.3 Review the privacy-screened implementation diff with the required code-review workflow and address confirmed findings before handoff.
