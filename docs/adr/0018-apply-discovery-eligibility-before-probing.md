# Apply discovery eligibility before probing

The discovery plan determines whether a source is enabled before its work
starts. External file disables match the basename using the disable input's
case folding. A registered resolver is skipped when its name or an ancestor
is disabled. Known query roots select their core categories and shared probes.
Ambiguous queries use full core discovery.

A fresh named entry can replace a resolver call once the source is eligible
and its identity and precedence are established. Entries retain the supported
Go types. Older named entries are rebuilt as they are needed. Successful nil
definitions participate in source precedence. CLI strict queries and missing
query placeholders retain their compatibility behavior.

`facts.As` preserves numeric digits in dynamic values using `json.Number`.
Concrete number destinations continue to use Go range checks. Explicit null
requires a destination that supports it or a custom decoder that accepts it.

Mount identity remains useful without capacity figures. Capacity collection
honors the discovery deadline and keeps a finite number of outstanding
probes. The schema marks capacity measurements conditional when unavailable.

The release workflow builds from the same commit as the native checks. Artifact
publication and the package tap update depend on successful native validation.
