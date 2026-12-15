## Why

Interface names such as eth0.100 are single map keys. Splitting every dot prevents strict selection and can expose disabled entries through a parent.

## What Changes

Facts SHALL interpret a backslash-escaped dot in a query or disable path as a literal dot within one segment.

## Capabilities

### Modified Capabilities

- `fact-disable-controls` gains a requirement for literal dots in structured paths.

## Impact

Limit escaping to path interpretation. Preserve ordinary external dotted fact names. Document quoting for the shell and configuration file.
