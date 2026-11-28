## MODIFIED Requirements

### Requirement: Reproducible release artifacts

The Go port SHALL produce versioned, installable release artifacts for all supported targets. Publication SHALL require successful native platform gates for the exact commit used to build the artifacts.

#### Scenario: dist target builds the artifact matrix

- **WHEN** `make dist` runs after DragonFly and illumos promotion
- **THEN** it MUST produce checksummed archives named `facts-<version>-<os>-<arch>` for linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64, windows/arm64, freebsd/amd64, freebsd/arm, freebsd/arm64, openbsd/amd64, openbsd/arm, openbsd/arm64, netbsd/amd64, netbsd/arm, netbsd/arm64, dragonfly/amd64, and illumos/amd64, with the version embedded in the binary and reported by `facts --version`

#### Scenario: install target

- **WHEN** `make install` runs with an optional `PREFIX`
- **THEN** it MUST install the `facts` binary into the standard binary location under that prefix, with no `facter` alias

#### Scenario: Release workflow publishes artifacts

- **WHEN** a release is cut after DragonFly and illumos promotion and the required native platform gates pass for the release commit
- **THEN** a CI workflow MUST build the `dist` matrix from that commit and attach the artifacts and checksums to the release
- **AND** the package tap update MUST depend on successful publication

#### Scenario: Release validation is missing or unsuccessful

- **WHEN** a required native gate for the release commit is missing, pending, cancelled, skipped, or failed, or a passing result belongs to another commit
- **THEN** the release workflow MUST withhold the archives, checksums, and package tap update

#### Scenario: Unsupported Go tuples are not invented

- **WHEN** release artifacts are built
- **THEN** Facts MUST NOT publish DragonFly or illumos architectures that the Go toolchain does not support
- **AND** Facts MUST NOT publish `solaris/amd64` until Oracle Solaris is separately validated and promoted
