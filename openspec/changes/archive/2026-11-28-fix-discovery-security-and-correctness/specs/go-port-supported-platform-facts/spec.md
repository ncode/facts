## MODIFIED Requirements

### Requirement: Virtualization and cloud parity
The Go port SHALL match Ruby-compatible virtualization, hypervisor, and cloud metadata behavior on supported platforms, subject to the EC2 credential exclusion below, and MAY expose accurate Facts-native virtualization detection when a supported platform has stable native indicators not covered by Ruby Facter.

#### Scenario: Virtualization and hypervisor facts
- **WHEN** supported-platform virtualization facts are resolved from Linux `virt-what`, cgroups, DMI, VMware, Xen, OpenVZ, Windows OEM/netkvm/WMI indicators, macOS indicators, FreeBSD virtualization indicators, OpenBSD DMI product/vendor indicators, NetBSD DMI indicators, DragonFly DMI/PCI indicators, illumos SMBIOS/PCI indicators, or other indicators identified by the parity audit
- **THEN** the Go port MUST match Ruby `virtual`, `is_virtual`, `hypervisors.*`, Xen, container, and nil/unknown behavior for supported detection paths
- **AND** it MUST report QEMU/KVM guests as virtual when those supported native indicators expose QEMU, SeaBIOS, or Virtio metadata

#### Scenario: Cloud metadata facts
- **WHEN** EC2, GCE, or Azure metadata is available, invalid, blocked by virtualization/provider checks, empty, or unavailable
- **THEN** the Go port MUST match Ruby cloud provider gating, request headers, metadata normalization, user-data behavior, nil values, and diagnostic behavior on supported platforms

#### Scenario: Credential categories advertised alongside inventory metadata

- **WHEN** EC2 metadata lists instance profile or instance identity role credential categories
- **THEN** collection MUST skip the credential directories and their descendants before requesting them
- **AND** ordinary metadata siblings MUST remain available while credential values MUST be absent from snapshots, queries, CLI output, diagnostics, and new cache writes

#### Scenario: An earlier version cached EC2 credentials

- **WHEN** discovery finds a fresh legacy cache group containing collected EC2 metadata that could include excluded branches
- **THEN** discovery MUST discard or refresh the unsafe entry before serving any of its metadata, including for full and explicitly queried output

### Requirement: Linux mountpoint size and capacity parity

Linux `mountpoints.<path>` size, used, available, and capacity SHALL match `df`/Ruby Facter, including on filesystems where the statfs fundamental block size (`f_frsize`) differs from the I/O block size (`f_bsize`). Block-count totals MUST be multiplied by `f_frsize` (falling back to `f_bsize` only when `f_frsize` is zero), and `capacity` MUST be computed as `used / (used + available)` using `f_bavail` for available space, not `used / size` using `f_bfree`. macOS/Darwin and FreeBSD MUST use `f_bsize` as the fundamental block size and report representable 64-bit byte counts independently of native integer width.

#### Scenario: Frsize differs from Bsize

- **WHEN** Linux `mountpoints` is resolved for a filesystem whose `f_bsize` is larger than its `f_frsize` (for example a virtiofs mount reporting `f_bsize` 256× `f_frsize`)
- **THEN** `size_bytes`, `used_bytes`, and `available_bytes` MUST equal the block counts multiplied by `f_frsize`, matching the bytes `df` reports for that mount

#### Scenario: Capacity uses available, not free

- **WHEN** Linux `mountpoints` capacity is computed for a filesystem with root-reserved blocks (`f_bfree` greater than `f_bavail`)
- **THEN** `capacity` MUST equal `used / (used + available)` using `f_bavail`, matching the percentage `df` and Facter report rather than `used / size`

#### Scenario: Full read-only mount reports 100 percent

- **WHEN** Linux `mountpoints` capacity is computed for a fully used read-only mount where `f_bavail` is zero
- **THEN** `capacity` MUST be `100%`, matching Facter, not `0%`

#### Scenario: macOS and FreeBSD mountpoints unchanged

- **WHEN** `mountpoints` is resolved on macOS/Darwin or FreeBSD for byte counts that already fit the native integer width
- **THEN** the `mountpoints` size and byte values MUST reflect the mathematical `f_bsize`-based totals, while `capacity` MUST follow the same `used / (used + available)` definition Facter and `df` use

#### Scenario: A large mount on 32-bit FreeBSD

- **WHEN** a FreeBSD ARM mount reports 4,194,304 blocks of 4,096 bytes, half used and half available
- **THEN** `size_bytes` MUST be 17179869184 and `used_bytes` and `available_bytes` MUST each be 8589934592
- **AND** human-readable size MUST describe 16 GiB and capacity MUST be 50%
