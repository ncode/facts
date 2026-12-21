## ADDED Requirements

### Requirement: Bounded work for independent subtree replacements

Replacing an assembled subtree SHALL invalidate only ranks below that path and preserve independent siblings and ancestor ownership.

#### Scenario: Independent parents

- **WHEN** external facts replace many registered subtrees
- **THEN** each replacement retains its value and the work for one replacement is independent of unrelated parents

#### Scenario: Later nested writes

- **WHEN** a replacement is followed by a dotted write
- **THEN** obsolete descendant ranks cannot affect the result and the new ancestor governs precedence
