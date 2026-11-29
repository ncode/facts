# Preserve strings in machine output

Facts uses YAML output for both Ruby Facter consumers and applications that
parse YAML with Go. An unquoted exponent such as `1e3` can become a numeric
value. Unquoted surrounding whitespace can also disappear on decode.

Facts quotes these string scalars so their values and types survive parsing.
This intentionally changes the YAML bytes for strings that were previously
emitted plain. The existing formatting rules still apply to other strings.

Mixed YAML mappings can be represented in JSON through unique string forms
of their keys. Formatting reports a collision before writing any output.
When YAML symbol normalization encounters a symbol alias and its literal
key, it uses the literal value consistently.
