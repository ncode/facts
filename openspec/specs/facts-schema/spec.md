# facts-schema Specification

## Purpose
TBD - created by archiving change facts-schema. Update Purpose after archive.

## Requirements

### Requirement: Published fact schema
Facts SHALL publish `docs/schema/facts.yaml` describing every supported fact: dotted path (with `*` patterns for dynamic key segments), value type, description, supported platforms, and a `conditional` marker for facts whose presence depends on host state.

#### Scenario: Schema answers what is supported
- **WHEN** a user consults `docs/schema/facts.yaml`
- **THEN** every fact the `facts` CLI can emit on a supported platform MUST be described there with its type, description, and platform list

### Requirement: Schema is machine-verified on every platform gate
A conformance test in the standard suite SHALL verify the schema against a live discovery on each platform gate.

#### Scenario: No undocumented facts
- **WHEN** the conformance test flattens a host discovery into leaf paths
- **THEN** every emitted path MUST match a schema entry whose platforms include the host platform, and the test MUST fail naming any unmatched path

#### Scenario: No overclaimed facts
- **WHEN** the conformance test runs on a platform
- **THEN** every non-conditional schema entry listing that platform MUST be present in the discovery, and the test MUST fail naming any missing entry

#### Scenario: Authoring report
- **WHEN** a contributor adds a fact and runs the conformance test's report mode
- **THEN** the output MUST list exactly the undocumented paths so the schema entry can be written

### Requirement: Contributors must keep the schema current
`CONTRIBUTING.md` SHALL state that new facts require a schema entry, enforced by the conformance test on the platform gates.

#### Scenario: Contributor guidance
- **WHEN** a contributor reads `CONTRIBUTING.md`
- **THEN** it MUST link `docs/schema/facts.yaml` and state that the platform gates fail on undocumented facts

### Requirement: OpenBSD and NetBSD schema coverage
Facts SHALL include OpenBSD and NetBSD in `docs/schema/facts.yaml` platform metadata for every fact those supported platforms can emit.

#### Scenario: Schema lists BSD-supported facts
- **WHEN** a fact can be emitted by OpenBSD or NetBSD discovery
- **THEN** the schema entry for that dotted path MUST include `openbsd`, `netbsd`, or both in `platforms` as appropriate

#### Scenario: Schema conformance runs in BSD gates
- **WHEN** the OpenBSD or NetBSD live platform gate runs
- **THEN** schema conformance MUST fail on undocumented emitted paths and on missing non-conditional schema entries for that platform

#### Scenario: Supported platform vocabulary includes BSDs
- **WHEN** a contributor reads the schema file or generates a conformance report
- **THEN** the supported-platform vocabulary MUST include `openbsd` and `netbsd` alongside `linux`, `darwin`, `windows`, and `freebsd`

#### Scenario: Supported fact pages are generated from schema
- **WHEN** `docs/schema/facts.yaml` changes platform support or fact metadata
- **THEN** the generated pages under `docs/supported-facts/` MUST be updated from the schema and `go test ./...` MUST fail if they drift

### Requirement: Schema-owned canonical fact spelling

Facts SHALL document one canonical dot-notation path for each supported fact concept across supported release targets. The schema MUST NOT document platform aliases for the same concept.

#### Scenario: Disk serial number has one schema path

- **WHEN** a contributor reads `docs/schema/facts.yaml`
- **THEN** disk serial numbers MUST be documented as `disks.*.serial_number`
- **AND** `disks.*.serial` MUST NOT be documented as a supported fact

#### Scenario: Generated supported-facts pages use canonical spelling

- **WHEN** supported-facts pages are generated from `docs/schema/facts.yaml`
- **THEN** Linux and FreeBSD disk serial numbers MUST appear as `disks.*.serial_number`
- **AND** no generated page MUST list `disks.*.serial`

### Requirement: BSD fact extension schema coverage
Facts SHALL document every newly emitted FreeBSD, OpenBSD, and NetBSD fact path in `docs/schema/facts.yaml`, including accurate platform lists and conditional markers.

#### Scenario: Schema lists newly emitted BSD facts
- **WHEN** this change adds a BSD-emitted fact path or extends an existing fact path to another BSD platform
- **THEN** the schema entry for that dotted path MUST include the newly supported platform in `platforms`
- **AND** the entry MUST be marked `conditional: true` when host state or probe availability controls whether it appears

#### Scenario: Generated supported-fact docs include extensions
- **WHEN** `docs/schema/facts.yaml` changes for a BSD fact extension
- **THEN** the generated pages under `docs/supported-facts/` MUST be regenerated from the schema
- **AND** the generated fact counts MUST reflect the new platform coverage

#### Scenario: Schema conformance validates BSD extensions
- **WHEN** FreeBSD, OpenBSD, or NetBSD schema conformance runs after this change
- **THEN** undocumented emitted BSD paths MUST fail the gate
- **AND** missing non-conditional BSD schema entries MUST fail the gate

### Requirement: DragonFly and illumos schema coverage
Facts SHALL include DragonFly and illumos in `docs/schema/facts.yaml` platform metadata only for facts those targets can emit through fixture-backed and native-validated discovery.

#### Scenario: Schema lists DragonFly and illumos facts
- **WHEN** a fact can be emitted by DragonFly or illumos discovery
- **THEN** the schema entry for that dotted path MUST include `dragonfly`, `illumos`, or both in `platforms` as appropriate

#### Scenario: Schema avoids aspirational target claims
- **WHEN** a fact has not been proven on DragonFly or illumos through deterministic tests and a native validation path
- **THEN** the schema entry for that dotted path MUST NOT include the unproven platform

#### Scenario: Conditional facts stay conditional
- **WHEN** host state, installed tools, VM metadata, disk layout, cloud metadata, zones, ZFS/Zpool availability, or privilege controls whether a DragonFly or illumos fact appears
- **THEN** the schema entry MUST be marked `conditional: true`

#### Scenario: Supported platform vocabulary includes promoted targets
- **WHEN** DragonFly and illumos complete promotion to supported release targets
- **THEN** the supported-platform vocabulary MUST include `dragonfly` and `illumos` alongside `linux`, `darwin`, `windows`, `freebsd`, `openbsd`, and `netbsd`

#### Scenario: Generated supported-fact docs include promoted targets
- **WHEN** `docs/schema/facts.yaml` changes platform support for DragonFly or illumos
- **THEN** the generated pages under `docs/supported-facts/` MUST be updated from the schema
- **AND** generated fact counts MUST reflect the new platform coverage

#### Scenario: Schema conformance validates promoted targets
- **WHEN** DragonFly or illumos schema conformance runs after promotion
- **THEN** undocumented emitted paths MUST fail the gate
- **AND** missing non-conditional schema entries MUST fail the gate

### Requirement: Plan 9 schema coverage
Facts SHALL include Plan 9 in `docs/schema/facts.yaml` platform metadata only for facts that Plan 9 discovery can emit through deterministic tests and native lab validation.

#### Scenario: Schema lists Plan 9-supported facts
- **WHEN** a fact can be emitted by Plan 9 discovery and is validated by the Plan 9 native gate
- **THEN** the schema entry for that dotted path MUST include `plan9` in `platforms`

#### Scenario: Schema avoids aspirational Plan 9 facts
- **WHEN** a fact has not been proven on Plan 9 through deterministic tests and a native validation path
- **THEN** the schema entry for that dotted path MUST NOT include `plan9`

#### Scenario: Conditional Plan 9 facts stay conditional
- **WHEN** host state, interface configuration, probe availability, or lab environment controls whether a Plan 9 fact appears
- **THEN** the schema entry MUST be marked `conditional: true`

### Requirement: Plan 9 platform vocabulary
Facts SHALL treat `plan9` as a supported platform vocabulary value after the first Plan 9 fact set is implemented.

#### Scenario: Schema validation accepts Plan 9
- **WHEN** schema validation reads `docs/schema/facts.yaml`
- **THEN** `plan9` MUST be accepted as a valid platform name alongside the existing supported platform names

#### Scenario: Unsupported platform names remain rejected
- **WHEN** schema validation reads an unknown platform name
- **THEN** the validation MUST fail rather than silently accepting the unknown name

### Requirement: Plan 9 supported-facts documentation
Facts SHALL publish generated supported-facts documentation for Plan 9.

#### Scenario: Generated Plan 9 supported-facts page
- **WHEN** `docs/schema/facts.yaml` lists any fact with `plan9` in `platforms`
- **THEN** the generated supported-facts documentation MUST include `docs/supported-facts/plan9.md`

#### Scenario: Generated docs stay in sync
- **WHEN** Plan 9 schema support changes
- **THEN** `go test ./...` MUST fail if `docs/supported-facts/plan9.md` is missing or drifted from the schema

### Requirement: Plan 9 schema conformance
Facts SHALL run schema conformance against native Plan 9 discovery in the Plan 9 release gate.

#### Scenario: Plan 9 undocumented emitted paths fail
- **WHEN** the Plan 9 schema conformance check flattens live Plan 9 discovery
- **THEN** every emitted path MUST match a schema entry whose `platforms` includes `plan9`

#### Scenario: Plan 9 overclaimed paths fail
- **WHEN** the Plan 9 schema conformance check runs
- **THEN** every non-conditional schema entry listing `plan9` MUST be present in live Plan 9 discovery

### Requirement: Flat grouped facts are represented as structured schema paths

Facts SHALL document grouped fact concepts as nested schema paths, not as multiple top-level flat names with embedded group meaning.

#### Scenario: Kernel schema is structured

- **WHEN** a contributor reads `docs/schema/facts.yaml`
- **THEN** kernel data MUST be documented under `kernel.*`
- **AND** the schema MUST include `kernel.name`, `kernel.release.full`, `kernel.release.major`, `kernel.release.minor`, and `kernel.version.full`
- **AND** `kernel.release.patch` MUST be documented as conditional
- **AND** `kernel`, `kernelmajversion`, `kernelrelease`, and `kernelversion` MUST NOT be documented as supported facts

### Requirement: String collections are represented as arrays

Facts SHALL document collection-valued facts as arrays, not as delimiter-separated strings.

#### Scenario: Filesystems and PATH schema are arrays

- **WHEN** a contributor reads `docs/schema/facts.yaml`
- **THEN** `filesystems` MUST have type `array`
- **AND** `path` MUST have type `array`

#### Scenario: ZFS schema is structured

- **WHEN** ZFS facts are documented
- **THEN** the schema MUST include `zfs.feature_numbers` as an array
- **AND** the schema MUST include `zfs.version` as a string
- **AND** `zfs_featurenumbers` and `zfs_version` MUST NOT be documented as supported facts

#### Scenario: Zpool schema is structured

- **WHEN** Zpool facts are documented
- **THEN** the schema MUST include `zpool.feature_numbers` as an array
- **AND** the schema MUST include `zpool.feature_flags` as an array
- **AND** the schema MUST include `zpool.version` as a string
- **AND** `zpool_featurenumbers`, `zpool_featureflags`, and `zpool_version` MUST NOT be documented as supported facts

#### Scenario: Supported fact pages reflect structured schema

- **WHEN** `docs/supported-facts/` pages are generated
- **THEN** the pages MUST show the structured kernel, ZFS, and Zpool paths
- **AND** the pages MUST show `filesystems` and `path` as arrays
- **AND** the pages MUST NOT list the removed flat facts

### Requirement: Schema semantics are shared

Facts SHALL use one internal schema contract for loading, validating, matching, and reporting schema entries used by conformance tests and supported-facts documentation.

#### Scenario: Conformance and docs use the same schema entries

- **WHEN** schema conformance and supported-facts generation read `docs/schema/facts.yaml`
- **THEN** both MUST use the same parsed entry model, platform vocabulary, conditional handling, and path matching semantics

#### Scenario: Unknown platforms fail consistently

- **WHEN** a schema entry lists an unknown platform
- **THEN** schema validation MUST fail for both conformance and documentation generation

### Requirement: Dynamic keyed schema paths are not open subtrees

Facts SHALL require emitted fact leaves under dynamic keyed maps to match documented child paths unless the schema explicitly marks the entry as an open subtree.

#### Scenario: Undocumented dynamic child fails

- **WHEN** discovery emits a leaf such as `disks.sda.serial`
- **AND** the schema only documents `disks.*` and `disks.*.serial_number`
- **THEN** schema conformance MUST report `disks.sda.serial` as undocumented

#### Scenario: Documented dynamic child passes

- **WHEN** discovery emits a leaf matching a documented dynamic child path such as `disks.sda.serial_number`
- **THEN** schema conformance MUST treat it as documented by `disks.*.serial_number`

#### Scenario: Explicit open subtree remains open

- **WHEN** discovery emits provider-shaped metadata under a schema entry explicitly marked as an open subtree
- **THEN** schema conformance MAY accept arbitrary descendants under that subtree

### Requirement: Installed packages are reported as source-namespaced record lists

Facts SHALL document the `packages` fact as a map from package-source key to an array of package records, where each record is one installed package identified by its fields, and records are never merged across sources.

#### Scenario: packages schema is source-namespaced arrays

- **WHEN** a contributor reads `docs/schema/facts.yaml`
- **THEN** `packages` MUST be documented as a map keyed by source
- **AND** each `packages.<source>` MUST have type `array`
- **AND** each array element MUST be a package record (a map), never a bare scalar
- **AND** the documented source keys MUST be `dpkg`, `rpm`, `pacman`, `apk`, `snap`, `flatpak`, `pkg`, `openbsd_pkg`, `pkgsrc`, `ips`, `nix`, `receipts`, `apps`, `homebrew`, `registry`, and `appx`

#### Scenario: package records carry name and version

- **WHEN** a package record is documented
- **THEN** it MUST include `name` and `version` as always-present strings
- **AND** `version` MUST be the package manager's verbatim native version string, not decomposed into separate epoch or release fields

#### Scenario: per-source identity fields are documented

- **WHEN** a source needs more than `name` and `version` to keep two installs distinct
- **THEN** the schema MUST document its identity fields: `architecture` for `dpkg`/`rpm`/`apk`, `type` and `tap` for `homebrew`, `branch` and `architecture` for `flatpak`, `store_path` for `nix`, `bundle_id` and `path` for `apps`, and `product_code` and `architecture` for `registry`

### Requirement: Package sources are keyed by the installed-package database

Facts SHALL key each package source by its installed-package database, never by a package-manager frontend or an artifact file format.

#### Scenario: frontends collapse to their database

- **WHEN** packages are read on a host managed with apt/aptitude or dnf/yum/zypper
- **THEN** they MUST be reported under `packages.dpkg` or `packages.rpm` respectively
- **AND** `packages.apt`, `packages.deb`, `packages.dnf`, `packages.yum`, and `packages.zypper` MUST NOT be documented as sources

#### Scenario: IPS is keyed ips, not pkg

- **WHEN** packages are read on illumos or Solaris
- **THEN** they MUST be reported under `packages.ips`
- **AND** `packages.pkg` MUST refer only to the FreeBSD and DragonFly pkgng database

### Requirement: Package records preserve every installed instance

Facts SHALL keep one record per installed package instance so that same-named installs are never collapsed.

#### Scenario: colliding installs are all kept

- **WHEN** a host has two installs sharing a name (dpkg multiarch, rpm multiversion kernels, homebrew formula and cask, flatpak branches, Windows x86 and x64)
- **THEN** `packages.<source>` MUST contain a distinct record for each
- **AND** the records MUST differ in at least one per-source identity field

#### Scenario: absent sources are omitted and never merged

- **WHEN** a package source's database is not present on the host
- **THEN** its `packages.<source>` key MUST be absent, not an empty array
- **AND** records from different sources MUST NOT be merged or deduplicated into one list

### Requirement: Linux distribution release requires a reported version

Linux operating-system and distribution release fields SHALL be conditional on the system publishing a release value.

#### Scenario: Rolling distribution omits its version

- **WHEN** the Linux distribution does not provide a VERSION_ID or other supported release value
- **THEN** missing operating-system and distribution release numbers MUST pass schema conformance
