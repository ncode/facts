## Why

Replacing 4,096 previously assembled subtrees took about 400 ms. Disjoint insertions of the same size took 2.7 ms. A full scan of rank records for every overwritten parent explains the difference.

## What Changes

Replacing an assembled subtree will invalidate only ranks below that path and preserve independent siblings and ancestor ownership.

## Capabilities

### Modified Capabilities

- `facts-library-api` covers bounded work for independent subtree replacements.

## Impact

Canonical tree construction, public discovery and formatting share the same collection implementation.
