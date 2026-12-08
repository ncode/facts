## Decisions

Use the existing path and ancestor ranks for nested replacements regardless of the incoming value shape. An explicit ancestor protects existing fields when sources arrive in reverse priority order. Missing siblings remain eligible. Equal-priority structural collisions retain their diagnostic. Traverse typed map and sequence elements when their types can hold another container. Keep primitive slices and custom serialization on their current paths so byte slices retain their JSON representation. Named maps with interface keys follow the same lookup and masking rules as unnamed mixed-key maps.

For bulk filesystem snapshots, return each available measurement immediately. An absent entry uses the existing per-mount probe with the same collection context, concurrency pool and deadlines. The mount retains its identity if the individual probe also fails.

## Verification

Exercise a dotted external scalar overriding a registered map, a typed array containing a mixed-key map, and an injected two-mount host whose bulk result omits one entry. Verify that only the missing mount receives an individual probe.
