## Context

Discovery already builds one plan for source loading, disables, cache policy, and query selection. The resolver descriptor table identifies core output roots and shared probes. Snapshot construction and CLI presentation share projection logic, and the existing native test workflow already defines the platform gates needed by releases.

## Goals / Non-Goals

Use those entry points to establish which work is eligible before it starts. Preserve the fact schema, operator input and CLI option surfaces, source precedence, and the release target matrix.

## Decisions

### Apply disables where work starts

Match external basenames with the same case folding used by the disabled set. Keep the real path for filesystem operations and provenance. Perform that check before opening the file, consulting its filename cache, or starting a command.

Use the existing fact hierarchy check before invoking a registered resolver. A disable of its name or an ancestor makes the registration ineligible. A descendant disable leaves the parent eligible and uses the existing pruning path. Use the plan's disabled set at both points so group expansion, ambient configuration, and `--no-block` flow through the same policy.

### Separate mount identity from capacity

Keep mount identity from enumeration and measure capacity through the Session host seam. Use a non-blocking native statistics path where available. Where a platform can block in a filesystem call, isolate the call from the discovery deadline and enforce a finite number of outstanding probes across discoveries. A timed-out probe keeps its slot until it finishes or is reaped. This bounds outstanding work even when a kernel call outlives cancellation.

Give capacity collection a finite budget under the caller context. Preserve measurements that finish and keep identity for mounts with unavailable measurements. Continue eligible work after a probe timeout while the caller context remains active. On cancellation, retain known facts and the context error. Reuse the existing byte calculations for successful measurements and make available capacity fields conditional in the schema where necessary.

### Choose the winner before interpreting nil

Track the difference between a successful nil value, an absent core value, and a failure. Choose the winner for an identical name before assembling its subtree. Set the library value from that winner so full and selected Snapshots agree and a replacement null cannot expose lower-priority descendants.

Carry presence into projection so the CLI can keep its established missing-query and strict-mode behavior. Use presence to keep a missing-query placeholder distinct from a real nested null. The YAML and HOCON branches can then emit empty collections and real nulls explicitly. Reuse the YAML scalar classification for keys that would parse as a date or another scalar type.

### Keep generic decode exact

Keep JSON field tags, range checking, and custom decoders through the existing `As` boundary. Check explicit nulls against destination types at positions that will be decoded, including nested fields and collection elements. Preserve ordinary handling of missing fields. A type that provides its own JSON decoder handles null according to that decoder's contract. Use `Decoder.UseNumber` for dynamic interface leaves, so callers can read the exact digits or convert them explicitly.

### Move safe named cache hits before resolution

Load external sources under the existing eligibility rules first. When the plan establishes the enabled winning registration, check its source-compatible named entry before invoking its callback. Apply the same shortcut to core work if its applicability and all relevant outputs can be established before probing. For sources whose winners or applicability can only be learned by evaluation, retain evaluation before named substitution and preserve reported failures. A miss or expired entry runs normal resolution. An expired entry stays unavailable when refresh fails.

Use a versioned encoding that preserves the exact supported scalar and collection types, including registered integer widths and integral-valued floats. Reuse the existing typed value codec where it can represent the cold value faithfully. Unsupported values can still be returned freshly. Keep atomic writes, per-member expiry, namespace and source checks, disable policy, and filename TTL precedence.

### Select core work from query dependencies

Plan from the requested roots, the effective dotted mode, and the existing output descriptors. Retain every contributor needed to assemble each selected root, including sibling values that a selected Snapshot or parent query can expose. Walk shared probe dependencies within the Session and defer eager setup to the consumers that need it. Use full core resolution for unrestricted discovery and query shapes whose matches cannot be proven. Keep external discovery and registered resolver eligibility consistent with their contracts.

### Bind native checks and artifacts to one release commit

Resolve the release tag to a commit SHA, then pass that SHA to a reusable form of the native test workflow and to the artifact build. Make successful completion of all required native gates a dependency of publishing archives and checksums. The tap update depends on publication. Use the existing native gate jobs as the source of platform policy so release validation and ordinary CI exercise the same checks. A workflow test or dry run can verify the dependency graph and SHA handoff before a release is cut.

## Risks / Trade-offs

- Remote capacity may be temporarily unavailable. Keep the mount's identity and surface only measurements that finished within the budget.
- A scoped query can lose data if it skips a category that shares an output root. Verify targeted results against full discovery in both CLI dotted modes and retain the full plan when the match is ambiguous.
- A cached winner can hide a source change if checked too early. Establish eligibility and precedence before substitution and exercise source changes and expiry in the regression tests.

## Migration Plan

Document the new `As` behavior, successful nil precedence, and the callback behavior under disables and explicit cache opt-in in the public Go API and changelog. Treat named entries from a format that cannot guarantee type fidelity as misses and repopulate them through normal resolution. Document the exact-commit release gate and how to rerun it after a failed or cancelled job.
