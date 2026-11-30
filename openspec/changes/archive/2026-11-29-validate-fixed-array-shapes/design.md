# Reject mismatched fixed array dimensions in typed views

## Context

The JSON decoder silently drops excess elements and pads short input when As targets a fixed-size Go array. The documented error contract promises to detect shape mismatches.

## Decisions

Extend the existing shape and null validation to compare lengths as it traverses the JSON representation. Retain encoding/json field resolution and the custom decoder boundary. Keep variable slices and valid exact-length arrays compatible.

## Acceptance and compatibility checks

Cover shorter, longer, exact and zero-length destinations, nested dimensions, variable slices and a custom unmarshaler. Run the root package and full suite.
