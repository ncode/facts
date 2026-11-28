## ADDED Requirements

### Requirement: Query scope applies to partial snapshots

Discovery SHALL apply the effective query selection to successfully collected facts when cancellation interrupts source loading or resolver execution.

#### Scenario: Cancellation between sources or registered resolvers

- **WHEN** a queried discovery has collected requested and unrelated values and cancellation interrupts the external or registered resolution stage
- **THEN** the snapshot MUST expose the completed requested values according to normal selection semantics and MUST omit unrelated facts
- **AND** the joined error MUST match the context error and retain earlier reportable source errors

### Requirement: One structured winner per fact name

Whole-tree output, iteration, lookup, generic decode, and CLI projection SHALL select the same winner for multiple non-nil definitions of an identical fact name, following external over registered over core precedence and existing ordering within each source tier.

#### Scenario: Competing maps define the same fact

- **WHEN** a registered map and an external map define the same fact with different values for a child and the registered map also contains a unique child
- **THEN** the whole tree, iteration, explicit query, and typed decode MUST expose the external map and its child value
- **AND** the lower-priority map's unique child MUST be absent from full and queried results

### Requirement: Managed commands have a bounded pipe drain

Core probes and executable external facts SHALL bound the time spent waiting for inherited output pipes after a deadline, cancellation, or direct-child exit.

#### Scenario: A descendant holds an output pipe

- **WHEN** a managed command times out or its direct child exits and a descendant keeps stdout or stderr open beyond the drain grace period
- **THEN** the runner MUST return by the end of that bounded grace period subject to scheduling tolerance and MUST classify incomplete output as a command failure
- **AND** caller cancellation MUST remain observable through the existing discovery error contract

### Requirement: Registered cyclic values survive discovery

Discovery and copying accessors SHALL preserve cycles in supported registered maps, slices, and pointers while isolating the source, snapshot, and returned graphs. Operations requiring JSON encoding SHALL report an error for cyclic data.

#### Scenario: Discover and access a cyclic fact

- **WHEN** a registered fact supplies a self-referencing map or slice
- **THEN** discovery MUST finish and copied values from tree, iteration, and lookup MUST preserve the cycle within each returned copy
- **AND** mutating a copy or the original value MUST leave the snapshot intact

#### Scenario: Decode a cycle or shared child

- **WHEN** a caller uses `As[T]` on a cyclic subtree
- **THEN** it MUST return the zero value and an error
- **AND** a compatible acyclic subtree containing a child shared by two branches MUST decode successfully
