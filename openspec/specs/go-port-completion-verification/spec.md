# go-port-completion-verification Specification

## Purpose
TBD - created by archiving change complete-supported-platform-go-port. Update Purpose after archive.

## Requirements

### Requirement: Supported-platform verification matrix
The Go port SHALL pass a defined verification matrix before release completion.

#### Scenario: Local deterministic gates
- **WHEN** maintainers validate deterministic Go behavior
- **THEN** `go test ./...`, `go test -race ./...`, gofmt checks, `go vet ./...`, and `git diff --check` MUST pass for the tracked Go port files

#### Scenario: Linux validation gates
- **WHEN** maintainers validate Linux behavior
- **THEN** Linux Go tests, Linux distro/container smoke coverage, and Linux CLI fact smoke checks MUST pass for representative supported Linux families

#### Scenario: macOS validation gates
- **WHEN** maintainers validate macOS/Darwin behavior
- **THEN** macOS host tests and CLI fact smoke checks MUST pass for representative macOS facts, including OS, networking, memory, processors, DMI, system profiler, mountpoints, uptime, and virtualization

#### Scenario: Windows validation gates
- **WHEN** maintainers validate Windows behavior
- **THEN** Windows CI or an approved Windows runner MUST pass Go tests and CLI fact smoke checks for OS, system32, networking, memory, processors, DMI, uptime, virtualization, FIPS, and timezone, using structured fact names only

#### Scenario: FreeBSD validation gates
- **WHEN** maintainers validate FreeBSD behavior
- **THEN** FreeBSD CI or an approved FreeBSD VM runner MUST pass platform-sensitive Go tests and CLI fact smoke checks for the FreeBSD release-gate fact set
- **AND** the optional amd64 lab wrapper path MAY provide additional local validation without replacing existing Lima coverage in this change

#### Scenario: OpenBSD validation gates
- **WHEN** maintainers validate OpenBSD behavior
- **THEN** OpenBSD CI or an approved OpenBSD VM runner MUST pass platform-sensitive Go tests and CLI fact smoke checks for OS, networking, memory, processors, DMI when supported, disks, partitions, mountpoints, uptime, virtualization, SSH, and timezone, using structured fact names only

#### Scenario: NetBSD validation gates
- **WHEN** maintainers validate NetBSD behavior
- **THEN** NetBSD CI or an approved NetBSD VM runner MUST pass platform-sensitive Go tests and CLI fact smoke checks for OS, networking, memory, processors, DMI when supported, disks, partitions, mountpoints, uptime, virtualization, SSH, and timezone, using structured fact names only

#### Scenario: DragonFly validation gates
- **WHEN** maintainers validate DragonFly after promotion
- **THEN** DragonFly CI or an approved DragonFly VM runner MUST pass platform-sensitive Go tests and CLI fact smoke checks for the DragonFly release-gate fact set, using structured fact names only

#### Scenario: illumos validation gates
- **WHEN** maintainers validate illumos after promotion
- **THEN** illumos CI or an approved illumos VM runner MUST pass platform-sensitive Go tests and CLI fact smoke checks for the illumos release-gate fact set, using structured fact names only

### Requirement: Benchmark and performance evidence
The Go port SHALL preserve performance discipline for hot-path changes.

#### Scenario: Hot-path benchmark requirement
- **WHEN** a change touches core fact collection, query/formatting, cache, config parsing, external fact loading, cloud metadata normalization, networking parsers, memory parsers, processor parsers, or mount/disk/partition parsers
- **THEN** maintainers MUST run repeated focused benchmarks before and after the change, record representative results in the change record (PR description or CHANGELOG), and avoid accepting unjustified regressions

#### Scenario: Cold compatibility exception
- **WHEN** a change only adds cold diagnostic compatibility or an error branch that does not run in normal collection paths
- **THEN** maintainers MAY skip benchmarks if the change record notes why no benchmark is needed

### Requirement: Measure CLI, discovery and snapshot workloads independently

The project SHALL provide repeatable measurements of fresh-process CLI latency, cold and prewarmed core discovery, command costs for scoped OS discovery and public snapshot reads.

#### Scenario: Native CLI invocation

- **WHEN** maintainers run the native CLI benchmark
- **THEN** each timed operation MUST launch the prebuilt CLI for a version fact, OS name or full JSON inventory with an empty config, external sources and persistent caching disabled
- **AND** the benchmark MUST distinguish all three workloads and reject a failed invocation

#### Scenario: Session state and scoped command measurements

- **WHEN** maintainers measure discovery
- **THEN** first-use operations MUST use new sessions and warm reads MUST start with a populated session
- **AND** scoped native OS name discovery MUST report per-command counts and elapsed time per operation without recording host values

#### Scenario: Public reads on a resolved inventory

- **WHEN** maintainers run the snapshot benchmarks
- **THEN** scalar and subtree lookup, whole-tree copying and typed decoding MUST exercise the public API on an already resolved snapshot
- **AND** each workload MUST report time and allocation metrics separately
