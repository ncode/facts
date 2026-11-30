## ADDED Requirements

### Requirement: Disable groups use canonical spelling

Fact-group expansion SHALL use case-insensitive matching for the configured group name and canonical fact names for its members, consistently for CLI, environment, and configuration inputs.

#### Scenario: Mixed-case group and member

- **WHEN** an operator disables a group whose declared name or member uses uppercase letters
- **THEN** the same canonical facts MUST be disabled as for the lowercase spelling
- **AND** a mixed-case child matched by a disabled group member MUST be pruned from its parent
