## Context

Literal queries scope core discovery by root. On a cold engine with all resolvers enabled, an unknown literal root alone runs none. Both `os.name` and the pair `os`, `os.name` run the same two matching descriptors once each. A wildcard under a known root such as `os.*` retains that root’s descriptors. An unknown wildcard root such as `app.*`, an ambiguous pattern such as `*` or no query at all selects the full plan. Registered and external sources run independently of that optimization.

## Goals / Non-Goals

Allow embedded inventories to skip all core work without changing the CLI, selection of external files, execution or decoding.

## Decisions

Store a negative flag so existing engines retain core discovery. Finish discovery after registered and external collection when set. Reuse normal filtering, caching, projection and error handling. A disabled-name list would also suppress registered or external facts with matching names.

## Risks / Trade-offs

An empty source set can result from configuration mistakes. Accept it as an empty inventory and document the behavior. Count resolver calls to catch accidental work even if projection hides it.

## Adoption

This first part of #37 stands alone. Use `facts.New(facts.WithoutCoreFacts(), facts.WithFact("app_version", resolveVersion))` for application inventory. Add `WithExternalDirs` to include files, or use it alone with the opt-out for external-only discovery. No other option enables core again. System defaults still enable their usual ambient inputs when requested.
