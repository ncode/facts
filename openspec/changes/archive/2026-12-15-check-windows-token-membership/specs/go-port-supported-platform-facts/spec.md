## ADDED Requirements

### Requirement: Language-independent Windows privilege

Windows SHALL determine administrative privilege from enabled membership of the built-in Administrators SID independently of display language.

#### Scenario: Enabled administrator

- **WHEN** the token has enabled administrator membership on a localized system
- **THEN** identity reports privileged and the privilege check permits SSH inventory

#### Scenario: Filtered token

- **WHEN** administrator membership is deny-only or absent
- **THEN** the privilege flag is false
