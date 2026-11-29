## ADDED Requirements

### Requirement: Primary IPv4 facts share one interface

Discovery SHALL derive the primary IPv4 address and its address-specific details from the selected primary interface. Missing IPv4 data on that interface SHALL stay absent. Platform-specific DHCP output SHALL retain its documented shape.

#### Scenario: Default route selects the second interface

- **WHEN** two interfaces have different IPv4 bindings and the default route selects the second
- **THEN** the primary name, address, mask and network describe the second interface

#### Scenario: Primary interface has no IPv4 address

- **WHEN** a configured primary interface has only IPv6 while another interface has IPv4
- **THEN** primary IPv4 facts remain absent
