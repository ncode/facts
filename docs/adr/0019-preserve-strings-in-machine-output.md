# Preserve strings in machine output

Facts uses YAML output for both Ruby Facter consumers and applications that
parse YAML with Go. An unquoted exponent such as `1e3` can become a numeric
value. Unquoted surrounding whitespace can also disappear on decode.

Facts quotes these string scalars so their values and types survive parsing.
This intentionally changes the YAML bytes for strings that were previously
emitted plain. The existing formatting rules still apply to other strings.

HOCON also quotes strings that would parse as booleans, numbers, or null.
Quoted HOCON strings use JSON-compatible escapes for control characters.

JSON, YAML, and HOCON represent mixed mappings through unique string forms
of their keys. Formatting reports a collision before writing any output.
Dotted lookup prefers an exact string key and reports an ambiguous alias as
missing. When YAML symbol normalization encounters a symbol alias and its
literal key, it uses the literal value consistently.

HOCON quotes the literal object key `include` because an unquoted occurrence
at the start of a field introduces an include directive.

YAML emits integral floats with a decimal point, retains the sign of zero,
and uses `.nan`, `.inf` and `-.inf` for nonfinite values. A native UTC
midnight value uses an ISO date. Other native time values use RFC 3339 with
fractional seconds as needed. This repairs the scalar types consumers recover
from machine output and retains the existing normalization of external inputs.
