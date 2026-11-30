# Scope persistent facts and resolve visible paths

An inventory caller needs the same visible value whether it asks for a whole
snapshot or one path. Facts resolves ordinary queries against the canonical
tree and force-dot CLI queries against their own presentation tree. A visible
literal key wins an exact lookup. A disabled array element occupies a null
slot in its parent so sibling indexes stay stable. Direct queries for the
disabled slot report it missing.

The CLI and built-in library facts can use host-scoped named cache entries.
Applications enable named caching for their registered or external values by
supplying both `WithCache()` and `WithCacheNamespace(id)`. Give independent
source configurations distinct namespace IDs. Matching IDs allow deliberate
reuse of compatible entries. Filename caches remain tied to the source path
and disable policy. A filename TTL controls freshness for all values from
that file.

Each named cache member has its own lifetime and is published atomically.
Entries from older versions without source provenance are ignored and
rebuilt on demand. Named and filename entries for external facts use
type-preserving encoding, and older filename entries are rebuilt on demand.

Metadata clients refuse redirects and keep a bounded pool of idle
connections. This applies to the production EC2, GCE, and Azure clients.
