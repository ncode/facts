## ADDED Requirements

### Requirement: Literal roots constrain core discovery

For literal queries the planner SHALL select only core descriptors that emit a requested root. A missing or operator-supplied root SHALL NOT widen core discovery. Requests with wildcards or no query SHALL retain conservative discovery.

#### Scenario: Mixed known and unknown roots

- **WHEN** a caller requests a core root and an unknown literal root together
- **THEN** only descriptors intersecting the requested roots run and the missing value keeps its normal result

#### Scenario: External-only or registered-only query

- **WHEN** the requested literal root is supplied outside the core catalog
- **THEN** source precedence and retrieval work without unrelated core probes
