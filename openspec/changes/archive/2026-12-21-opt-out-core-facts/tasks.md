## 1. Discovery

- [x] 1.1 On a cold engine with all resolvers enabled, count core calls for unfiltered, unknown, targeted and overlapping queries, plus known-root (`os.*`), unknown-root (`app.*`) and ambiguous (`*`) wildcards. Verify that overlapping queries run each matching descriptor once.
- [x] 1.2 Add WithoutCoreFacts and prove zero core calls and zero core cache reads for all query shapes.

## 2. Library contract

- [x] 2.1 Use populated fixtures and recording probes to assert zero implicit config, environment fact, directory and cache accesses for empty and registered-only engines. Test empty, registered-only, external-only and mixed engines. Include same-name precedence, disabled names, repeated options, system defaults in both orders and cache isolation.
- [x] 2.2 Verify partial errors and distinguish absent, resolved nil and failed facts via Snapshot.Value and Discover errors. Check concurrent refreshes and immutable snapshots.
- [x] 2.3 Document planner behavior, add a runnable registered-only example, update CHANGELOG.md and state that existing callers need no migration.
- [x] 2.4 Run gofmt, go test ./..., go vet ./..., go test -race . ./internal/engine ./internal/app and strict OpenSpec validation.
