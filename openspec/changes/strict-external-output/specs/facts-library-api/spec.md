## ADDED Requirements

### Requirement: Strict JSON executable output

When JSON-only mode is selected, the library SHALL require exactly one JSON object with optional surrounding whitespace from any executor and apply existing fact name and value validation before accepting it. It SHALL reject other output without fallback and SHALL prevent cached values from bypassing validation.

#### Scenario: Valid objects
- **WHEN** either runner emits an empty object or an object containing nested arrays, numbers and nulls
- **THEN** discovery succeeds using the standard JSON value normalization

#### Scenario: Invalid output
- **WHEN** output is empty, malformed, a non-object, YAML-only, key-value text or followed by non-whitespace
- **THEN** discovery reports a decoding failure and preserves unrelated successes

#### Scenario: Invalid fact in valid JSON
- **WHEN** a syntactically valid object contains a rejected name or value such as an escaped null byte
- **THEN** discovery reports a decoding failure, publishes and caches no facts from that source and omits the offending data from diagnostics

#### Scenario: Compatibility
- **WHEN** no format option is provided or a static file is loaded
- **THEN** the existing decoding rules apply, including silently skipping malformed static JSON

### Requirement: Executable caches respect decoding policy

Built-in executors SHALL isolate both filename and named entries by decoding policy. Custom execution SHALL remain uncached. Static files SHALL retain their existing cache behavior.

#### Scenario: Reuse within a policy
- **WHEN** the same eligible executable is selected twice within a positive filename TTL under the same decoding policy
- **THEN** the second discovery MUST reuse the first successful result without executing again

#### Scenario: Change decoding policy
- **WHEN** a fresh filename or named entry exists only for the other decoding policy
- **THEN** neither policy may read or overwrite the other's values, even in a shared namespace
- **AND** an executable entry predating strict decoding MUST be eligible only for compatibility mode

### Requirement: Inspectable external failures

For reported failures, library errors SHALL distinguish no eligible source when required, selection rejection, execution failure, local timeout, parent cancellation or deadline, output overflow and decoding failure via Go error inspection. Library-generated diagnostics SHALL omit raw output and environment values.

The engine SHALL retain the first command cancellation cause through cleanup and report any subsequent parent error separately. Existing silent compatibility skips SHALL remain successful.

#### Scenario: Cleanup outlasts the parent deadline
- **WHEN** the local timeout or output limit cancels execution first and the parent deadline expires during cleanup
- **THEN** callers can inspect both the original command failure and the parent deadline error
- **AND** a parent cancellation that occurred first MUST NOT be classified as a local timeout

#### Scenario: Empty collection
- **WHEN** no eligible source exists
- **THEN** default discovery succeeds and a selector requiring a source can report the distinct no-source error

#### Scenario: Concurrent source failures
- **WHEN** several sources fail in one discovery while another discovery succeeds
- **THEN** joined errors retain inspectable causes, successful facts remain available and no failures leak to the other discovery

## MODIFIED Requirements

### Requirement: Diagnostics via structured logging

Engine diagnostics SHALL flow through `log/slog` with mapped severities and contract-pinned text except for sanitized library external diagnostics, SHALL be discarded by default, and SHALL preserve once-only emission semantics per Engine. There SHALL be no package-global diagnostic sink: every diagnostic raised during discovery — including those from config-file parsing, the persistent cache, fact-group TTL parsing, and canonical-tree collection collisions (the default collection the Snapshot exposes) — SHALL be routed to the Engine's logger, not to a process-global handler. Collisions that arise only from a format-time transform (the CLI's `--force-dot-resolution`), not from the canonical tree, are out of scope of this requirement.

#### Scenario: Silent by default

- **WHEN** an Engine constructed without `WithLogger` encounters warn-class conditions (e.g. an invalid external-fact file in an opted-in directory)
- **THEN** discovery proceeds, the fact is skipped per input-contract semantics, and nothing is written to any process-global logger or stderr

#### Scenario: Diagnostics routed to the consumer's logger

- **WHEN** an Engine is constructed with `WithLogger` and a once-only diagnostic condition occurs repeatedly within and across discoveries on that Engine
- **THEN** the diagnostic is emitted to the supplied logger with the applicable safe message text and mapped severity, exactly once per Engine

#### Scenario: Config, cache, and group diagnostics reach the logger

- **WHEN** an Engine constructed with `WithLogger`, `WithConfigFile`, and `WithCache` encounters a config read failure, a cache write failure, or an unparseable group TTL during discovery
- **THEN** each diagnostic is emitted to the supplied logger with its mapped severity, rather than discarded or sent to a process-global handler

#### Scenario: Canonical-tree collision is reported once at discovery

- **WHEN** a resolved fact value collides with a dotted child in the canonical tree (e.g. `os` resolves to a scalar while `os.name` also resolves)
- **THEN** the collision is emitted once to the Engine's logger at error severity during discovery, and is not re-emitted when the resulting Snapshot is formatted

#### Scenario: Format-time-only collisions under force-dot resolution are out of scope

- **WHEN** two typed (custom or external) facts collide only when `--force-dot-resolution` expands their dotted names (e.g. `myapp.version` and `myapp.version.major` with no plain `myapp`), so they do not collide in the canonical tree and both appear in the Snapshot as flat keys
- **THEN** no collision diagnostic is emitted at discovery, matching Facter 4.10.0, which under `global.force-dot-resolution` also silently drops the colliding fact with no diagnostic on stderr at any log level (the facts CLI drops error-class diagnostics regardless)

#### Scenario: Error-class diagnostics reach the library logger

- **WHEN** an Engine constructed with `WithLogger` raises an error-class diagnostic (a collection collision, an unsupported cache group for an external fact, or an unparseable TTL unit)
- **THEN** the diagnostic is emitted to the supplied logger at error severity, even though the facts CLI's stderr handler drops error-class lines

#### Scenario: Successful command emits sensitive stderr
- **WHEN** an executable succeeds with nonempty stderr in either library decoding mode
- **THEN** the engine MUST warn without including stderr content and retain the decoded facts
- **AND** library errors, their exposed causes and logs MUST omit raw output, environment values, unsafe callback text and rejected data
