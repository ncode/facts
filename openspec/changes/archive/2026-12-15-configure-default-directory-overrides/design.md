## Context

Discovery reads the native directory first and the last definition of a name wins.

## Goals / Non-Goals

Allow either default tier to win. Preserve explicit directory order and the ability of external facts to override core and registered facts.

## Decisions

Omitting `global.allow-facter-overrides` preserves existing compatibility precedence. With a list, skip compatibility definitions of native names unless explicitly listed. An empty list protects every native name. Keep source execution order and apply environment facts last. Apply the policy after filename cache reads so a policy change works with a warm cache.

## Risks / Trade-offs

Both tiers still run executable sources. This setting controls precedence only. Parent and child names continue to follow existing dotted collision rules.
