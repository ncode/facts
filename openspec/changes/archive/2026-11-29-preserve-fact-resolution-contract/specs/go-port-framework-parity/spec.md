## ADDED Requirements

### Requirement: Version queries honor external environment facts

A single facterversion query SHALL honor the same external environment precedence as an ordinary discovery when external facts are enabled.

#### Scenario: No default external directories

- **WHEN** an enabled environment source supplies facterversion and the operator queries only that fact
- **THEN** the value MUST agree with the same fact in a multi-query result
