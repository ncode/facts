## Context

Disable rules act on individual fact paths. Shared registered maps can lose data outside the named path, and typed collections can retain disabled values.

## Goals

- Copy only the containers along a disabled path so an independent path to a shared value remains intact.
- Support indexed lookup and masking on typed Go arrays and slices, retaining the position of every element.

## Decisions

Use path-local copies during pruning. A missing path is a no-op, so disabling a nonexistent descendant cannot delete a pre-existing empty map. Reuse one index check for tree lookup, disable normalization, and pruning. When a typed sequence needs a null slot, expose the affected sequence as a list with its original element values and positions. Other paths retain their original types.

## Verification

Use focused regressions for the reported cases and the repository's normal checks for the affected surfaces.
