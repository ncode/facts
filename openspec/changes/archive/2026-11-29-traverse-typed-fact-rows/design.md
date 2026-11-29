# Respect dotted paths inside typed fact rows

## Context

Go registrations can provide slices or arrays of string-keyed typed maps. An indexed field currently disappears from dotted lookup while the same disabled field remains visible in parent reads.

## Decisions

Keep unmodified typed values on the existing copy path. Use the reflected string key type for lookup and copy only a row whose descendants change for masking. Use existing map pruning semantics for nested branches and retain sequence slot positions.

## Acceptance and compatibility checks

Exercise public Value and As queries with named keys, a disabled mixed-case field, an unaffected row and unchanged registered input.
