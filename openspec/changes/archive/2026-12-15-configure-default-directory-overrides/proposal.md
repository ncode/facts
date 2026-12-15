## Why

Operators can intentionally override a Facts-native file from an existing Facter directory. During migration they also need a way to prefer the native file while keeping other compatibility facts.

## What Changes

Document the current default and add a list of fact names allowed to override native definitions in default directories.

## Capabilities

### Modified Capabilities

- `facts-native-input-surface` gains configurable default directory precedence.

## Impact

The CLI and system-following Go engines share the config parser and external loader.
