## Why

Full EC2 inventory can include temporary role credentials. The same review found seven ways discovery can return inconsistent values, ignore configuration, or fail to finish safely in an embedding process.

## What Changes

1. **BREAKING** Exclude EC2 role credential branches before collection and prevent older cache entries from reintroducing them into inventory.
2. Honor disable rules and query selection on partial snapshots, including intermediate ancestors of separately emitted dotted names.
3. Apply source precedence consistently to whole-tree output and individual lookups of structured facts.
4. Preserve exact integers across persistent cache reads.
5. Bound the time spent waiting for command output pipes held open by descendants.
6. Apply external filename TTLs before reading a data file or running an executable fact.
7. Preserve cyclic registered values during discovery and return ordinary errors from operations that require a JSON tree.
8. Report accurate mount byte counts above 2 GiB on 32-bit FreeBSD.

## Capabilities

### New Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` covers safe EC2 metadata and architecture-independent mount sizes.
- `fact-disable-controls` covers intermediate ancestors and partial results.
- `facts-library-api` covers snapshot selection, precedence, cycles, and command cancellation.
- `go-port-framework-parity` covers numeric cache fidelity and filename-based external caching.

## Impact

Affects cloud collection, discovery, projections, persistent caching, command execution, and filesystem reporting. The implementation includes public library and CLI regression tests, a compatibility decision for the security exclusion, and a changelog entry. Existing inventory exports may already contain credential data. Upgrading the collector only protects subsequent collections and cache reads.
