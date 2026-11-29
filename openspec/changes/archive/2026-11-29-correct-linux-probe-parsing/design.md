## Context

The Linux route fallback assumes a gateway is present. Mount filtering treats sibling path prefixes as special mount trees, and the partition probe misreads hex-escaped labels.

## Goals

- Read the interface after the route's dev token.
- Filter the proc and sys mount trees at directory boundaries.
- Decode hexadecimal escapes from lsblk pair output.

## Decisions

Retain the existing probe order and fixture seams. Parse the dev field from a usable default route, preserve mounts whose path begins similarly to a special directory, and decode the pair format already used by the lowest supported util-linux versions. Keep mount collection and sizing behavior separate from these parsing fixes.

## Verification

Use focused regressions for the reported cases and the repository's normal checks for the affected surfaces.
