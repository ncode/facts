## Context

Native tests assume Unix scripts, conventional TCP listeners and a larger fact inventory than the Plan 9 profile promises. A listener panic hides subsequent failures.

## Goals / Non-Goals

Restore useful native regression coverage on Plan 9. No change to release targets or production resolution.

## Decisions

Check supported fields and explicit unavailable values against the platform contract. Exercise native script fixtures where possible and isolate listener limitations to HTTP fixtures. Keep existing checks elsewhere.

## Risks / Trade-offs

Broad exemptions could hide regressions. Validate the specific platform branch on Plan 9 and run the host suite for shared assertions.

## Fixture choices

- Check the CLI query map for explicit nulls and the library tree for omitted roots. Keep processor count, memory totals, primary interface and lowercase path checks.
- Give the pruning test a fixed versioned OS file so the resolver has a release to remove.
- Use the APE shell on Plan 9 with literal echo output. Feed binary data through a separate file because shell arguments cannot represent NUL.
- Use paired in-memory connections on Plan 9 so HTTP redirects, cancellation, connection reuse and idle expiry still run. Keep the system loopback transport on other platforms. This covers HTTP semantics without testing the Plan 9 TCP stack.
