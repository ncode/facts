## Context

Linux systems supply kernel identity even when core commands are missing. A rolling distribution can legitimately omit its own release number. Native mount calls can remain blocked after their callers time out.

## Goals / Non-Goals

- Return the same Linux kernel release and version independently of command installation.
- Bound outstanding mount work while preventing one unavailable mount from occupying several slots.

## Decisions

- Read the Linux release through a Session-injectable native probe and keep the system call in a Linux build-tagged file. Preserve the existing release-component parser and output fields.
- Share only in-flight mount work by host and path, with a separate key for a bulk filesystem-stat call if needed. A completed call is removed from the in-flight set. Each caller waits against its own context and budget.
- Mark distribution release fields conditional where no version is supplied. Keep checking version fields for versioned Linux fixtures.
- Carry the existing fixture changes into this change. Use wide expected sizes and pass the discovered sleep executable to the timing fixture as an argument.

## Risks / Trade-offs

- A native call still occupies one slot until it returns. The finite limit protects the process when several distinct mounts are stalled.
- Concurrent callers may see the same measurement. Each later request can collect again once the in-flight call finishes.
