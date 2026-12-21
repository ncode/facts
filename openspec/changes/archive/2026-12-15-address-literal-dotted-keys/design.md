## Context

Interface names such as eth0.100 are single map keys. Splitting every dot prevents strict selection and can expose disabled entries through a parent.

## Goals / Non-Goals

Facts SHALL interpret a backslash-escaped dot in a query or disable path as a literal dot within one segment. Keep existing fact names and output shapes.

## Decisions

Use shared segment parsing for lookup and pruning. Preserve query spelling in selected output and real map keys in parent output. Keep unescaped dots as traversal delimiters and existing array indices intact.

## Risks / Trade-offs

Limit escaping to path interpretation. Preserve ordinary external dotted fact names. Document quoting for the shell and configuration file.

## Verification

Exercise strict CLI and Go lookup, parent pruning, adjacent nested keys and ordinary dotted queries.
