## Context

The discovery plan already owns disable policy, configured sources, and presentation mode. Discovery builds a canonical tree and supports both persistent named fact caches and caches for complete external files. These changes keep policy in those existing boundaries and test the behavior through public entry points.

## Goals / Non-Goals

Use the documented configuration subset, the existing fact hierarchy, and injected host probes as the basis for the fixes. Tests use synthetic cloud and BSD data and exercise a 32-bit runtime. Full HOCON support and native ARM runners are outside this change.

## Decisions

1. **Indexed disable.** Reuse the same map-key and array-index interpretation for lookup and pruning. Delete disabled object fields. Mask a disabled array element as null in parent output and the cache while preserving its index. Carry enough disabled-path information to make explicit queries for the masked slot, its descendants, and equivalent index spellings report missing. Keep genuinely resolved null values distinguishable. Apply the filter to fresh, cached, and partial results and before cache writes.
2. **Cache isolation.** Use source provenance when substituting an ordinary cache hit. `WithCache()` keeps the shared built-in cache and source-identified filename caching. For registered and external facts in the library, named caching requires `WithCacheNamespace(id)` together with `WithCache()`. Treat equal namespace IDs as explicit permission to share compatible entries and document that callers choose a distinct ID for each independent source configuration. Keep these entries separate from CLI and core entries. Encode namespace and member identities into safe filenames. A fresh source that wins precedence determines which cache entry can substitute its value.
3. **BSD sizes.** Parse byte and block inputs into fixed-width values. Check block-to-byte multiplication and keep RAM, swap, disk, and partition sizes wide through assembly, capacity calculation, and formatting. Use the existing convention of emitting a native integer where it fits and a wide integer otherwise. Execute injected fixtures on a 32-bit CI runtime, using a Linux 386 test build for platform-independent BSD parsers and retaining the existing BSD cross-build gates.
4. **Cloud transport.** Reject redirects in the shared production metadata client and let existing non-success handling deal with the response. Share a proxy-free transport with bounded idle connections and a finite idle timeout. Keep the provider-specific timeout, request context, and header checks. Use local fixtures to assert that redirects are refused before a follow-up request.
5. **Config scoping.** Use quote-aware, section-aware scanning for the pinned subset. Recognize direct keys in their owning sections and retain the compatibility placements already pinned by tests, such as `blocklist` and `external-dir` in `cli`. Preserve document order for repeated options, native disable precedence, accepted comments and paths, and existing invalid-file diagnostics. Treat unknown sections and quoted value contents as opaque.
6. **Canonical queries.** Build lookup and presentation from the same resolved tree for each dotted mode. An exact visible flat key takes precedence over walking segments with the same spelling. Otherwise walk the visible nested value. Track explicitly resolved nil facts and existing wildcard semantics as query cases, with collision handling shared with tree construction. For CLI force-dot output, use the resolved view for that mode. Keep the public Snapshot on the default mode.
7. **Named cache freshness.** Give each member its own timestamp and use atomic replacement per member. A miss or write for one member leaves its siblings and their timestamps intact, including overlapping discoveries from separate processes. Treat queries as output selection. Keep group selection longest-prefix first, prefer a direct TTL over an equally specific group, and break remaining ties by ascending group name. Persist provenance with member data so migration and reads can distinguish incompatible entries.
8. **Filename cache types.** Version the complete-source cache encoding. Represent normalized numbers with explicit types, including integral-valued floats and wide signed or unsigned integers, recursively through maps and arrays. Keep type metadata separate from user keys. Preserve supported nonnumeric values and source order. A cache entry from the earlier lossy encoding is a miss and is replaced after successful source evaluation.

## Risks / Trade-offs

- Cold caches after upgrade may cause a one-time increase in source resolution. Discard incompatible entries on lookup and retain atomic publication of successful results.
- A namespace is a caller-selected reuse boundary. Document the source identities it represents and test two independent engines, deliberate sharing, and CLI isolation.
- Query precedence changes can affect consumers who relied on a hidden path winning lookup. Retain explicit nil, wildcards, collision diagnostics, and force-dot scenarios alongside the new contract tests.
- The 32-bit parser job exercises arithmetic on the target width. Native BSD system interfaces continue to be covered by their existing platform gates.

## Migration Plan

Start using the versioned cache layouts automatically. Rebuild named entries lacking provenance and filename entries lacking numeric type information from eligible sources. Document `WithCacheNamespace` for library users who need persistent named caching of registered or external facts. Record the compatibility changes in an ADR and changelog entry.
