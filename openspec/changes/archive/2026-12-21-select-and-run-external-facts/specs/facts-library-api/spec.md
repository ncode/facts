## ADDED Requirements

### Requirement: Select eligible external files before loading

When external loading is enabled, a configured selector SHALL see all eligible static files and executables across configured directories before any file cache lookup, decoding or execution. The engine SHALL preserve standard eligibility, configured directory order, descending filename order and original precedence. It SHALL retain only the first occurrence of each cleaned absolute path for selection.

If external loading is disabled, discovery SHALL skip both callbacks. Otherwise, after successful enumeration while the context remains active, the engine SHALL invoke the configured selector once even for an empty set. Each candidate SHALL have an opaque discovery-scoped ID. The engine SHALL validate the complete selection against its original candidates before loading any file.

#### Scenario: Reordered or edited candidate copy
- **WHEN** a callback reorders its copy, changes a path and returns a candidate ID
- **THEN** the engine loads only the original source for that ID, ignoring callback edits

#### Scenario: Cancellation during selection
- **WHEN** the parent is canceled before the selector returns valid IDs
- **THEN** discovery returns the parent error without reading file caches, loading files or starting commands

#### Scenario: Exactly one required
- **WHEN** a selector requires one source and receives zero or multiple candidates
- **THEN** discovery reports the rejection, loads no directory facts and retains successful environment, registered and core facts

#### Scenario: Subset selected
- **WHEN** the selector returns valid distinct IDs in arbitrary order
- **THEN** only those sources participate, once each in original order without a second directory scan

#### Scenario: Collection cannot be validated
- **WHEN** enumeration fails for a reason other than a missing directory, or the selector returns an error or duplicate, unknown or stale IDs
- **THEN** no directory source runs and discovery reports the error

### Requirement: Bounded external execution

The library SHALL allow a custom executor independently of selection. The engine SHALL provide the selected executable descriptor, a derived context and bounded stdout and stderr writers. Both runners SHALL share decoding, normalization, precedence and partial failure handling. Static files SHALL bypass the executor.

#### Scenario: Bounds and cleanup
- **WHEN** either stream exceeds its own limit or the local deadline expires
- **THEN** the engine cancels the command context, rejects its output and allows unrelated work while the parent remains active

#### Scenario: Descendant holds an inherited pipe
- **WHEN** a custom process runner encounters an open pipe after direct-child exit, cancellation or timeout
- **THEN** the runner MUST bound pipe draining, reap its direct child and report incomplete output as failure before returning control

#### Scenario: Parent cancellation
- **WHEN** the discovery context ends during execution
- **THEN** discovery starts no further commands and returns completed facts and the parent context error

#### Scenario: Concurrent discoveries
- **WHEN** two discoveries use the same callbacks
- **THEN** selection, writers, results and errors remain isolated and custom executor results never reuse or populate persistent caches
