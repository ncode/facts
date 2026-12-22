# Facts (Go port)

## Unreleased

### Added

- Use `facts.WithExternalFormat(facts.JSONOnly)` to require one JSON object
  from each executable. Built-in runners cache each decoding policy separately.
- Library users can inspect `facts.ExternalError` with `errors.As` and match
  categories with `errors.Is`. Migrate from parsing diagnostic text. Library
  warnings now omit command stderr in all modes. CLI warnings are unchanged.

- Select eligible external files before loading with `facts.WithExternalSelector`
  or supply a bounded runner with `facts.WithExternalExecutor`. Both are opt-in.
  Existing callers need no changes. Custom execution bypasses persistent caching.

- Use `facts.WithoutCoreFacts()` for registered or external inventory without
  running core resolvers. Existing callers need no changes.

- Use `global.allow-facter-overrides = ["site"]` to let Facter-compatible
  files override only `site` in the native default directory. An empty list
  protects all native names. Omitting the key preserves existing precedence.

- New `packages` fact: the installed packages on the host, namespaced by the
  package database they come from — `packages.dpkg`, `packages.rpm`,
  `packages.pacman`, `packages.apk`, `packages.snap`, `packages.flatpak`,
  `packages.nix` (Linux); `packages.pkg` (FreeBSD/DragonFly),
  `packages.openbsd_pkg`, `packages.pkgsrc`, `packages.ips`; `packages.receipts`,
  `packages.apps`, `packages.homebrew` (macOS); and `packages.registry`,
  `packages.appx` (Windows). Each source is an array of `{name, version, ...}`
  records with per-source identity fields (architecture, product_code, bundle_id,
  and so on); sources are never merged, and a source is omitted when its database
  is absent. Scope is system package databases (language/runtime managers are out
  of scope). The whole probe is skippable with `--disable packages`.
- Fact disabling is now a first-class, facts-native control. Disable any fact
  or fact group with `--disable a,b`, the `FACTS_DISABLE=a,b` environment
  variable, or the `facts.conf` `disable` key; the Facter `blocklist` key keeps
  working as its compatibility alias, and `--no-block` clears every disable
  source. Disabling is resolution-gated — a gateable resolver is skipped when
  every top-level root it can emit is disabled; when any sibling root remains
  enabled, the resolver runs and only disabled output is pruned. An explicitly
  queried fact disabled by the environment or config emits a one-line stderr
  diagnostic.
- Release artifacts and cross-compile CI now include `arm` and `arm64` for
  FreeBSD, OpenBSD, and NetBSD.
- Added native-gated Plan 9 (`plan9/amd64`) fact support for canonical
  OS/kernel identity, hostname, architecture/hardware, memory total, processor
  count/ISA/models, basic IPv4 networking, uptime, timezone, path, schema docs,
  a native `rc` release gate, and CI cross-compile coverage. Plan 9 release
  artifacts remain a separate promotion decision.

### Changed

- EC2 discovery fetches metadata and user data concurrently. The conditional
  AWS facts are now documented for OpenBSD, NetBSD, DragonFly BSD, and illumos.
- BSD uptime uses the kernel directly. OpenBSD reports seconds during the
  first minute after boot, and DragonFly falls back to the age of PID 1 if
  the kernel uptime implies a boot before the Unix epoch.

- Reduce typed decode and legacy formatting overhead for large structured facts.

- Cloud discovery reuses an unavailable token endpoint result within one run and renegotiates when the service requires authentication.

- Windows queries can collect a single package source or DMI class. Full Windows inventory batches compatible PowerShell queries.

- Eligible CLI identity queries skip unrelated system and network probes. Wildcards under a known root limit core discovery to the categories that supply that root.

- Replacing many independent structured facts avoids repeatedly scanning unrelated paths.

- On macOS, queries for the OS, kernel, or filesystems skip unrelated
  System Profiler reports. Virtualization can still share the hardware report.

- Large groups of dotted facts reuse tree branches during assembly, reducing
  memory allocation and processing time.

- Narrow queries limit core work to relevant categories and shared probes.
- Fresh, source-compatible named cache entries can skip eligible callbacks.
  Named cache entries now preserve supported Go value types and rebuild on
  first use after upgrading.
- `facts.As` returns `json.Number` for dynamically decoded numbers and rejects
  explicit null for destinations that cannot represent it.
- Release artifacts and checksums require passing native checks for the exact
  commit used to build them.
- Internal, behavior-preserving refactor of CLI option intake and fact
  disabling/gating metadata: runtime parsing now derives from the shared option
  registry, core fact gating and built-in fact groups derive from one engine
  descriptor table, and CLI fast-path/list-group external directory planning
  uses the engine's discovery planning seam. No CLI flags, output bytes,
  diagnostics, input precedence, or fact shapes change.
- Internal, behavior-preserving refactor of the discovery engine: fact
  resolvers now reach the host only through the run-scoped Session seam, with
  an automated check freezing that boundary. Category assembly reads platform
  identity and environment through the Session so windows/plan9 paths are
  exercisable with a fake host; the host-virtualization signals are gathered
  once per discovery instead of up to three times; cloud metadata transport is
  consolidated in one helper; and dead/test-only entrances (`detector.go`, the
  `query.go` Select delegates, the `LoadExternalFacts` facade, `filehelper.go`,
  the version fast path's crutch exports) are removed. No public API, CLI flag,
  output, input-source precedence, diagnostic, or cache behavior changes.

### Security

- Builds now require Go 1.26.12 or newer to include the standard-library security fixes.

- External filenames use consistent case folding for disables. Fully disabled
  registered facts are skipped before their callbacks run.
- Disable rules now cover array elements and their fields. Cloud metadata
  clients reject redirects and expire idle connections.
- Library-supplied facts use named persistent caches only when the caller
  supplies `WithCacheNamespace`. Cache hits preserve source precedence.

- EC2 inventory skips instance profile and instance identity role credential
  branches before retrieving metadata. Discovery discards old cache groups
  containing EC2 metadata. Review access to any previously exported inventory.

### Fixed

- Report resolver and file durations in --timing output instead of repeating total discovery time.

- Support literal dots in structured query and disable paths with `\.` (for example `eth0\.100`).

- Honor zero MemAvailable on Linux when computing available memory, usage and capacity.

- Determine Windows administrator membership from the effective token in every display language.

- Resolve short hostnames before reverse DNS lookup and honor discovery cancellation.

- Prefer the Windows default route when selecting the primary network adapter.

- Omit `os.release` when uname returns no version on macOS, DragonFly BSD, NetBSD, or OpenBSD.

- Higher-priority nested values can replace a lower-priority map. Typed rows containing mixed-key maps decode through the Go API. On macOS and FreeBSD, missing entries in the bulk mount snapshot use the remaining probe budget for an individual lookup.

- JSON output rejects mixed YAML keys that become the same JSON object member
  name, including inside arrays, on Go 1.27 as well as Go 1.26.

- `facts.As` returns an error and the zero value when a fixed-size array has the wrong length, including inside a struct, map, pointer or sequence.

- HOCON quotes literal `include` keys. YAML preserves the types of integral floats, infinities, NaN and native date or timestamp values.

- Looking up an unknown literal fact or an external-only fact now skips unrelated core probes, including expensive Windows discovery commands.

- On multihomed systems, the top-level IPv4 address, network, netmask and DHCP server now come from the selected primary interface.

- Dotted lookups and disable rules now reach fields inside registered arrays and slices of typed string-keyed maps.

- Release packaging and cleanup reject competing writers in one output directory. Cleanup preserves neighboring files when the output path contains spaces.

- Release publication now requires Linux container and distribution checks
  to pass for the commit used to build the archives.

- Linux discovery handles gateway-free default routes, retains ordinary mounts
  with names that start like special filesystem paths, and decodes escaped
  partition labels.

- YAML and HOCON keep mixed scalar-key mappings structured and report key
  collisions. HOCON preserves strings that resemble other scalar types, and
  dotted lookups report ambiguous key spellings as missing.

- Disabling a nested path preserves sibling branches that share the same
  registered value. Indexed disable rules also mask elements of typed arrays
  and slices while retaining their positions.

- Distribution builds checksum exactly their selected archives, including
  Linux-only and Windows-only builds in a reused output directory.

- Cache TTL units are case-insensitive. The Go library reports unsupported
  units through its configured logger.

- YAML symbol aliases give precedence to their literal keys. JSON output
  renders mixed YAML mappings and reports key collisions. YAML output
  preserves whitespace and numeric-looking strings when parsed.

- Nested external maps keep precedence over registered children. Queries
  reach case-sensitive child keys, and Go snapshots preserve typed nil
  collections.
- Disable controls match configured group names and their members without
  regard to case. Single `facterversion` queries honor environment overrides.

- Linux reports the kernel release without requiring an installed `uname`
  command. The schema allows rolling distributions to omit release numbers.
- Concurrent discoveries share outstanding filesystem capacity probes for
  the same mount, leaving probe capacity available for healthy mounts.

- Mount capacity measurements are bounded on Linux, macOS, and FreeBSD.
  Mount identity remains available when a capacity measurement times out.
- An explicitly resolved nil overrides a competing lower-priority value.
- YAML and HOCON preserve empty collections, nested nulls, and masked array
  positions. YAML preserves string keys that look like other scalar types.
- Queries agree with visible flat and structured facts. Configuration parsing
  recognizes supported keys in their owning sections.
- Named cache members expire independently with deterministic TTL precedence.
  Filename cache hits preserve normalized numeric types.
- BSD ARM memory, swap, disk, and partition byte counts retain 64-bit precision.

- Partial discovery honors disabled facts and query scope. Whole-tree and
  individual views agree on the winning source for a structured fact.
- Persistent cache hits preserve exact integers. Filename TTLs reuse all
  eligible facts from an external file or executable across queries.
- Fact commands bound the wait for output pipes held open by descendants.
- Go snapshots preserve cycles in registered values. Typed decoding reports an
  error for a cyclic subtree.
- FreeBSD ARM mount facts report byte counts above 2 GiB accurately.

- Fully disabled multi-output and shared-output core resolvers now skip their
  probe work, including demand-driven DMI/GCE sharing; enabled sibling roots,
  output pruning, queries, cache behavior, and disable diagnostics are unchanged.
- The DragonFly `disks`/`partitions` probe no longer reports empty memory-disk
  (`md`) phantoms and no longer fans out `disklabel` across non-existent slice
  targets. It skips `md`/`cd` pseudo-devices and enumerates only the slice nodes
  that actually exist (`/dev/<dev>s<N>`), so on a host with many memory disks
  discovery drops from hundreds of `disklabel` spawns to a handful. Real disks,
  their partitions, and attached file-backed (`vn`) disks are unchanged.
- Linux DHCP lease discovery now matches explicit dhclient interface names
  exactly, so a lease for a similarly named interface such as `eth0-backup`
  is not attributed to `eth0`, and parses lease blocks without being confused
  by braces inside comments or quoted strings. Malformed lease blocks,
  unterminated quoted strings, and malformed interface values no longer stop
  later valid blocks from being scanned or suppress lease filename fallback,
  and file-level interface declarations with multiple unqualified historical
  lease blocks now use the latest DHCP server identifier. Multiple exact
  matching lease blocks now let the latest matching block control the server
  value, preventing stale servers from older leases when the newest lease has
  no `dhcp-server-identifier`, and commented DHCP server option text is no
  longer treated as a real DHCP server.
- YAML output now renders map values inside sequences with flow-map braces,
  preserving each key when a nested sequence item has more than one map key.
- Plan 9 `system_uptime.days`, `system_uptime.hours`, and
  `system_uptime.seconds` now use the same 64-bit numeric value types as other
  supported platforms.
- Snapshot lookups and defensive copies now clone mutable values, including
  pointer targets, pointer-bearing map keys, and cyclic graph references,
  instead of returning shared Snapshot state for the public fact graph.
- QEMU/KVM lab guests on OpenBSD, NetBSD, DragonFly BSD, illumos, and Windows
  now report `virtual: "kvm"` and `is_virtual: true` when native DMI/SMBIOS,
  PCI, or WMI indicators expose the VM.
- Full fact output now omits empty optional top-level networking strings, such
  as illumos `networking.ip6`, `networking.netmask6`, `networking.network6`,
  and `networking.scope6` when no primary IPv6 address is available.
- Mountpoint entries with no stat, device, filesystem, or option data are now
  omitted instead of rendering empty maps such as `mountpoints."/": {}`.
- Linux `os.release` is now omitted when `/etc/os-release` has no
  `VERSION_ID`, including Arch Linux; `BUILD_ID=rolling` is not treated as an
  operating system release.
- NixOS, Rocky Linux, and AlmaLinux `os.release` now split dotted
  `VERSION_ID` values into `major` and `minor`, matching `os.distro.release`.

## v0.0.3 - 2026-06-18

### Added

- DragonFly BSD and illumos are now supported `amd64` targets with core
  OS/kernel, networking, memory/swap, processor, uptime/load, mountpoint,
  schema, dist, cross-compile, and GitHub VM release-gate coverage. illumos
  is validated as illumos/OmniOS only; Oracle Solaris remains out of scope.
- OpenBSD and NetBSD are being promoted to supported targets with core fact
  resolvers, schema metadata, local smoke targets, release-gate scripts, and
  GitHub VM/cross-compile coverage.
- Conditional ZFS and zpool facts are now emitted on FreeBSD and NetBSD when
  usable `zfs upgrade -v`/`zpool upgrade -v` output is available.
- BSD fact coverage now includes NetBSD mountpoint byte/capacity fields,
  BSD interface operational state, FreeBSD interface DHCP/speed/duplex,
  FreeBSD GEOM partition type and disk rotation metadata, and OpenBSD/NetBSD
  `dmi.product.version` when the native DMI source exposes it.
- FreeBSD mounted partitions now report `partitions.*.filesystem` from the
  mounted filesystem, and illumos now emits partition size/filesystem facts
  from VTOC slices when the native tools expose them.
- illumos now emits DMI facts from `/usr/sbin/smbios` when the host exposes
  BIOS, chassis, manufacturer, and product metadata.
- DragonFly BSD now emits DMI facts from `kenv smbios.*`, mirroring the
  FreeBSD BIOS, manufacturer, and product metadata.
- DragonFly BSD falls back to `/usr/local/sbin/dmidecode` for DMI facts when
  the host exposes no usable `kenv smbios.*` keys.
- Added generated per-platform supported fact pages under
  `docs/supported-facts/`, derived from `docs/schema/facts.yaml` and checked
  by `go test ./...`.

### Changed

- **BREAKING**: Replaced the Ruby-era flat kernel facts with a structured
  `kernel` map. `kernel.name`, `kernel.release.full`, `kernel.release.major`,
  `kernel.release.minor`, `kernel.release.patch` (only when a patch component
  exists), and `kernel.version.full` replace the removed `kernel`,
  `kernelrelease`, `kernelmajversion`, and `kernelversion` facts. No
  compatibility aliases are emitted (ADR-0011).
- **BREAKING**: `filesystems` and `path` are now arrays instead of
  delimiter-separated strings. `filesystems` is an array of filesystem type
  names; `path` is an array of PATH entries split on the platform path-list
  separator, with empty entries omitted.
- **BREAKING**: ZFS and zpool facts are now structured. `zfs.feature_numbers`
  (array) and `zfs.version` (string) replace `zfs_featurenumbers` and
  `zfs_version`; `zpool.feature_numbers` (array), `zpool.feature_flags`
  (array, when present), and `zpool.version` (string) replace
  `zpool_featurenumbers`, `zpool_featureflags`, and `zpool_version`.
- **BREAKING**: Linux disk serial numbers now emit as
  `disks.*.serial_number` instead of `disks.*.serial`, matching the
  schema-owned canonical spelling used for disk serials across supported
  targets (ADR-0011).
- Engine diagnostics now flow through a single seam — the per-Engine
  `log/slog` logger. The package-global diagnostic handlers
  (`SetWarningHandler`/`SetDebugHandler`/`SetErrorHandler`) and the
  process-global `warn`/`debug`/`reportError` are removed. A library Engine
  built with `WithLogger` now also receives the diagnostics previously routed
  to the global sink — config-file parsing, the persistent cache, fact-group
  TTL parsing, OS-hierarchy detection, and canonical-tree collection
  collisions (the last reported once at discovery, at error severity). The
  `facts` CLI stderr output is unchanged: the same `WARN Facts -`/`DEBUG
  Facts -` lines, and error-class engine diagnostics remain dropped. This
  last point is Facter-aligned, not a gap: when `--force-dot-resolution`
  expands dotted typed facts and two collide, the colliding fact is silently
  dropped with no diagnostic — matching Facter 4.10.0, validated in-VM
  (silent drop, empty stderr at every log level, exit 0).

## v0.0.2 - 2026-06-16

### Changed

- The frozen porting records (the port tracker, the append-only migration
  log, the parity ledger, and the Ruby internals reference) are consolidated
  into `docs/HISTORY.md` and removed; the repository history was
  subsequently flattened to a single initial commit (see `docs/HISTORY.md` —
  the Ruby history remains in upstream puppetlabs/facter).
  `CONTRIBUTING.md` is rewritten for Facts
  (build/test/bench commands, TDD rules, platform scope, release gates, the
  OpenSpec workflow, and the Ruby Facter comparison technique), and the Ruby
  Facter 4.0.x release notes this file inherited from upstream are removed.
- **BREAKING**: Renamed the shipped binary and user-visible identity to
  `facts` (ADR-0008, superseding ADR-0004). `make build` produces `./facts`,
  `make install` installs `facts`, `make dist` produces
  `facts-<version>-<os>-<arch>` archives, and the man page moves to
  `man/man8/facts.8`; no `facter` alias or symlink is shipped (the
  `bin/facter` cutover shim is removed), so invoking `facter` no longer
  works. Stderr diagnostics rebrand the program name token only — `WARN
  Facts -`, `ERROR Facts::OptionsValidator -`, `Facts failed to read config
  file …` — message structure and text are otherwise unchanged. Facts-native
  input names become the primary operator surface, with the facter-named
  reads kept as the compatibility tier (native wins when both are present):
  `/etc/facts/facts.conf` (Windows `C:/ProgramData/facts/facts.conf`) is
  consulted before the facter.conf default paths with the first existing
  file winning; `FACTS_<name>` environment facts load alongside
  `FACTER_<name>` and win name collisions; and the facts-native
  external-fact directories (`/etc/facts/facts.d`, `~/.facts/facts.d`,
  `<ProgramData>/facts/facts.d`) are searched ahead of the existing
  facter/puppetlabs ones. The default cache path's facter-named segment is
  renamed (`/opt/puppetlabs/facts/cache/cached_facts`); caches regenerate
  with no compat read. Fact names (`facterversion`, `os.*`, …), output
  formats, and `facter.conf` semantics are unchanged; hosts with
  existing facter configuration keep working through the compat reads. See
  `docs/FACTER_CONF_COMPATIBILITY.md`.
- **BREAKING**: Removed legacy alias facts entirely (ADR-0007). The canonical
  structured tree (`os.name`, `networking.hostname`, `processors.count`, …) is
  the only fact surface: the ~150 Ruby-era flat aliases (`operatingsystem`,
  `hostname`, `fqdn`, `processorcount`, `memorysize`, `ssh*key`, `sshfp_*`,
  `mtu_*`, `sp_*`, `lsb*`, …) no longer resolve in any output mode, explicit
  query, or library Snapshot — `facter operatingsystem` prints nothing and
  exits 0 (a missing-fact error under `--strict`). The `--show-legacy` and
  `--no-show-legacy` flags are gone and fail as unknown options, the
  `show-legacy` `facter.conf` key is inert like any other unrecognized key,
  and a `legacy` blocklist entry loads without error and blocks nothing. The
  default `key => value` text format (Ruby's "legacy format") is unrelated
  and unchanged. The alias-to-structured migration table is in
  `docs/adr/0007-no-legacy-facts-structured-tree-only.md`.
- **BREAKING**: Removed the Ruby custom-fact DSL layer (ADR-0006). No `.rb`
  fact file is read from any source: the `--custom-dir`, `--no-ruby`,
  `--no-custom-facts`, and `--trace` CLI flags are gone and now fail as
  unknown options (`--trace` only ever controlled Ruby custom-fact exception
  backtraces); `FACTERLIB` is ignored; the `custom-dir`, `no-ruby`,
  `no-custom-facts`, and `cli.trace` `facter.conf` keys are inert like any
  other unrecognized key; and `facts.WithCustomDirs` is removed from the Go
  API. A `.rb` file in an
  external-fact directory is still skipped with a warning. External facts
  (data files, executables, `FACTER_*` environment variables) and
  programmatic `facts.WithFact` registration are the input contract; see
  `docs/CUSTOM_FACT_MIGRATION.md` for the pattern mapping.
- **BREAKING**: Removed Ruby runtime and Puppet package-version built-in facts.
  Core discovery no longer emits `ruby` or `aio_agent_version`, and
  `puppetversion` is no longer resolved by executing Puppet.
- **BREAKING**: Removed the `--puppet`/`-p`/`--no-puppet` CLI flags (ADR-0009).
  Facts implements Facter's input/output contract, not Puppet's runtime
  behavior: it no longer auto-discovers Puppet's agent plugin-fact destination
  (`vardir/facts.d`) or warns about pluginsync'd Ruby plugin facts. The flags
  now fail as unknown options. Facter's own external-fact directories (the
  `…/puppetlabs/facter/facts.d` defaults and the rest of the default set) are
  unchanged; to load Puppet's agent-synced module facts, pass `--external-dir
  /opt/puppetlabs/puppet/cache/facts.d` (platform/user equivalent). The inert
  `EngineConfig.Puppet` field is also removed.
- **BREAKING (Go API only)**: Removed the Ruby-compatible Go API — the ~58
  package-level exports (`Value`, `ToHash`, `Resolve`, `Add`, `Flush`,
  `Search`, message and option toggles, …) and all package-global mutable
  state. Ruby compatibility is promised only at the CLI process
  boundary; CLI stdout/stderr behavior and operator fact sources (external
  facts, `facter.conf`) are unchanged.
- **BREAKING (Go API only)**: Renamed the root package `facter` → `facts` to
  match the module path `github.com/ncode/facts`. The shipped binary kept
  the name `facter` at the time (ADR-0004); it is now `facts` per the
  ADR-0008 entry above.
- Facts that cannot resolve a value or do not apply to the platform are now
  omitted instead of emitted as empty placeholders, converging each
  platform's default output on Ruby Facter's fact set: `augeas` is absent
  when no augparse binary exists (no more `{version: ""}`), `disks` and
  `partitions` are absent when no devices enumerate (e.g. macOS),
  `processors.speed` is absent when the speed is unknown (e.g. Apple
  Silicon), `fips_enabled` resolves only on Linux and Windows, `os.selinux`
  resolves only on Linux, and `dmi` and `filesystems` are absent when their
  probes resolve nothing. `processors.extensions` is kept as
  accurate additional data and documented as a deliberate deviation in the man
  page COMPATIBILITY section. Operator-supplied external facts with empty
  values are unaffected — the change is in the core resolvers, not the
  formatter.

### Added

- A published, gate-enforced fact schema: `docs/schema/facts.yaml` documents
  every supported fact as a dotted path (with `*` patterns for dynamic key
  segments) carrying its type, description, platforms, and a `conditional`
  marker for facts whose presence depends on host state. A conformance test
  (`TestFactsSchemaConformance`) rides all platform CI gates and fails
  on undocumented facts and on non-conditional entries the platform does not
  emit; its `-schema-report` mode lists exactly what a new fact still needs
  documented. `CONTRIBUTING.md` gains the matching "Adding facts" rule and
  the FreeBSD gate now runs the root-package tests so the schema is verified
  there too.
- The embeddable library API: immutable, hermetic-by-default `facts.Engine`
  built via `facts.New` with functional options (`WithConfigFile`,
  `WithExternalDirs`, `WithCache`, `WithFact`, `WithLogger`,
  `WithSystemDefaults`); explicit `Discover(ctx, queries...)` returning an
  immutable `Snapshot` with dotted `Value` queries (`ErrFactNotFound` vs
  resolved-nil), `Tree`, `All` iteration, and generic `facts.As[T]` decode;
  partial-results-with-joined-errors discovery; `log/slog` diagnostics with
  per-engine once-only dedup (discarded by default).
- `context.Context` now bounds all fact resolution: command execution,
  external-fact scripts, and EC2/GCE/Azure metadata HTTP requests honor
  cancellation and deadlines.
- Upgraded the module to Go 1.26 (`go 1.26.0` directive; CI follows via
  `go-version-file`). Applied the `go fix` modernizers and the new stdlib
  idioms: `sync.WaitGroup.Go` replaces the `Add`/`Done` dance and
  `errors.AsType` replaces `errors.As` target-variable extraction. The
  Green Tea garbage collector is now on by default.
- Fact keys in the default text format are colorized by nesting depth,
  cycling a fixed ANSI palette (cyan, yellow, green, magenta, blue) per
  level; values, braces, and punctuation stay uncolored. This is a Facts
  extension — Ruby Facter's `--color` only affects diagnostics. Color is on
  by default when writing to a terminal and off otherwise, so piped and
  redirected output carries no escape sequences; `--color` forces it on,
  `--no-color` turns it off, and `--json`/`--yaml`/`--hocon` output is
  always byte-identical with and without color.

### Fixed

- Hardened framework boundaries around untrusted inputs: unsafe cache group
  names are ignored instead of escaping the cache directory, external fact
  files and executable output are size-limited, YAML/HOCON keys are escaped
  when needed, built-in probes use a sanitized system `PATH`, statfs byte math
  clamps overflow, and CI now runs `govulncheck`.
- The default `key => value` text format is now byte-compatible with Ruby
  Facter 4.10.0's `LegacyFactFormatter` in all three modes (full output,
  single query, multiple queries): nested strings are double-quoted, map
  entries and array elements carry separating commas, arrays render one
  element per line, multi-query nil values render empty with top-level
  strings unquoted, and single-query structures keep their enclosing braces
  with nested quoting intact. Full output expands embedded `\n` sequences to
  real newlines exactly like Ruby; single-query output does not. The
  previous hand-rolled tree walk (no commas, unquoted nested strings,
  single-line arrays, and a divergent query-mode path) is replaced by one
  pipeline that replicates Ruby's pretty-printed-JSON transforms, quirks
  included.
- `memory.swap` is omitted entirely on hosts without swap (zero total) on
  every platform, matching Ruby Facter; previously macOS and FreeBSD hosts
  without swap reported a zeroed swap subtree (and `memory.swap.encrypted`
  could appear alone on Linux).

- `networking.hostname` now reports the short host name (the node name up to
  the first dot) instead of the full node name, matching Ruby Facter:
  `networking.domain` is the remainder (falling back to the resolver
  search/domain configuration when the node name is undotted) and
  `networking.fqdn` stays `hostname.domain`. On a macOS host named
  `dream-factory.lan` this fixes `networking.hostname` from
  `dream-factory.lan` to `dream-factory`.
- `networking.interfaces` now includes interfaces that carry no addresses,
  reporting their MTU like Ruby Facter's getifaddrs-driven map. On macOS this
  surfaces the default `gif0` and `stf0` tunnel interfaces that were
  previously missing.
- Primary IPv6 selection for `networking.ip6`, `networking.network6`, and
  `networking.scope6` is now pinned as a deliberate, documented deviation
  from Ruby Facter: routable addresses on the primary interface win over
  link-locals — global scope first, then unique-local, then link-local —
  where Ruby reports the first-bound address (on macOS often the `fe80::`
  link-local). A primary interface carrying only link-local IPv6 still
  reports it with `scope6` `link`, matching Ruby. Documented in the man page
  COMPATIBILITY section.
