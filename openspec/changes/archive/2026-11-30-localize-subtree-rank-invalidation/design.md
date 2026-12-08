## Context

Replacing 4,096 previously assembled subtrees took about 400 ms. Disjoint insertions of the same size took 2.7 ms. A full scan of rank records for every overwritten parent explains the difference.

## Decisions

Keep ownership metadata aligned with dotted path segments. Replacing a node discards its descendants as a unit. Preserve ancestor priority, borrowed input maps, equal-priority collisions, explicit nulls and literal flat keys. Exercise both replacement-heavy and ordinary construction.

## Verification

- Add a checked replacement benchmark and cover subsequent writes and sibling preservation.
- Localize rank invalidation in the shared collection path.
- Compare repeated replacement and disjoint benchmarks and run the collection and public contract tests.
