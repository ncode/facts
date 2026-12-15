## ADDED Requirements

### Requirement: Routed Windows primary interface

Windows SHALL prefer an eligible interface with a default route, ranking routes in each family by combined route and interface metric.

#### Scenario: Several adapters

- **WHEN** an addressed host-only adapter sorts before two eligible routed interfaces
- **THEN** the routed interface with the lower effective cost supplies primary identity

#### Scenario: Unavailable route

- **WHEN** no usable route matches an inventoried interface
- **THEN** selection falls back to the existing addressed-interface order
