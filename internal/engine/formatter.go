package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// FormatOptions selects the presentation format for a Projection.
type FormatOptions struct {
	JSON     bool
	YAML     bool
	HOCON    bool
	Colorize bool
}

// BuildFormatter selects a formatter using Ruby's formatter factory precedence.
func BuildFormatter(opts FormatOptions) func(*Projection) (string, error) {
	switch {
	case opts.JSON:
		return FormatJSON
	case opts.YAML:
		return FormatYAML
	case opts.HOCON:
		return FormatHOCON
	default:
		return func(projection *Projection) (string, error) {
			return FormatLegacyColored(projection, opts.Colorize), nil
		}
	}
}

// FormatJSON renders a Projection using Facter's JSON presentation contract.
func FormatJSON(projection *Projection) (string, error) {
	var value map[string]any
	if projection.Shape() == ShapeFullTree {
		value = projection.FullTree()
	} else {
		value = projection.MultiQueryValues()
	}

	var normalized any = value
	if needsJSONNormalization(value, 16) {
		var err error
		normalized, err = JSONValue(value)
		if err != nil {
			return "", fmt.Errorf("format json: %w", err)
		}
	}
	out, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return "", fmt.Errorf("format json: %w", err)
	}
	return string(out), nil
}

// Deep or cyclic inputs go through the cycle-aware normalizer. Ordinary
// inventories can be encoded directly without copying every map and slice.
func needsJSONNormalization(value any, remainingDepth int) bool {
	if remainingDepth == 0 {
		return true
	}
	switch v := value.(type) {
	case map[any]any:
		return true
	case map[string]any:
		for _, child := range v {
			if needsJSONNormalization(child, remainingDepth-1) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if needsJSONNormalization(child, remainingDepth-1) {
				return true
			}
		}
	case nil:
		return false
	default:
		// Typed rows can contain interface-keyed maps at any depth.
		t := reflect.TypeOf(v)
		switch t.Kind() {
		case reflect.Map:
			if t.Key().Kind() == reflect.Interface {
				return true
			}
		case reflect.Array, reflect.Slice:
		default:
			return false
		}
		switch t.Elem().Kind() {
		case reflect.Interface, reflect.Map, reflect.Array, reflect.Slice:
			return true
		}
	}
	return false
}

// FormatYAML renders a Projection using Facter's YAML presentation contract.
func FormatYAML(projection *Projection) (string, error) {
	value := any(projection.textQueryValues())
	if projection.Shape() == ShapeFullTree {
		value = projection.FullTree()
	}
	normalized, err := JSONValue(value)
	if err != nil {
		return "", fmt.Errorf("format yaml: %w", err)
	}
	out := strings.Join(yamlLines(normalized, 0), "\n")
	if out == "" {
		return "", nil
	}
	return out + "\n", nil
}

// FormatHOCON renders a Projection using Facter's HOCON presentation contract.
func FormatHOCON(projection *Projection) (string, error) {
	shape := projection.Shape()
	var value any
	switch shape {
	case ShapeEmpty:
		return "", nil
	case ShapeFullTree:
		value = projection.FullTree()
	case ShapeSingleQuery:
		value = textQueryValue(projection.facts[0])
	default:
		value = projection.textQueryValues()
	}
	normalized, err := JSONValue(value)
	if err != nil {
		return "", fmt.Errorf("format hocon: %w", err)
	}
	if shape == ShapeSingleQuery {
		return hoconScalar(normalized), nil
	}
	values := normalized.(map[string]any)
	if shape == ShapeFullTree {
		return strings.Join(hoconLines(values, 0, false), "\n") + "\n", nil
	}
	lines := make([]string, 0, len(values))
	for _, key := range sortedKeys(values) {
		lines = append(lines, quoteOutputString(key)+"="+hoconScalar(values[key]))
	}
	return strings.Join(lines, "\n") + "\n", nil
}

// FormatLegacyColored renders legacy text and, when colorize is set, wraps each
// key in an ANSI color chosen by its nesting depth. The rendering replicates
// Ruby Facter's LegacyFactFormatter byte for byte: pretty-printed JSON rewritten
// through Ruby's exact transform pipeline, quirks included.
func FormatLegacyColored(projection *Projection, colorize bool) string {
	switch projection.Shape() {
	case ShapeEmpty:
		return ""
	case ShapeFullTree:
		return legacyCollectionText(projection.FullTree(), colorize)
	case ShapeSingleQuery:
		return legacySingleQueryText(projection.SingleQueryValue(), colorize)
	default:
		values := projection.MultiQueryValues()
		for key, value := range values {
			if value == nil {
				values[key] = ""
			}
		}
		out := legacyCollectionText(values, colorize)
		return legacyTopLevelStringRE.ReplaceAllString(out, "$1 => $2")
	}
}

// FormatLegacy renders a Projection using the uncolored legacy presentation.
func FormatLegacy(projection *Projection) string {
	return FormatLegacyColored(projection, false)
}

func yamlLines(value any, depth int) []string {
	indent := strings.Repeat("  ", depth)
	switch v := value.(type) {
	case map[string]any:
		lines := make([]string, 0, len(v))
		for _, key := range sortedKeys(v) {
			child := v[key]
			if childMap, ok := child.(map[string]any); ok && len(childMap) != 0 {
				lines = append(lines, indent+yamlKey(key)+":")
				lines = append(lines, yamlLines(childMap, depth+1)...)
				continue
			}
			if childSlice, ok := child.([]any); ok && len(childSlice) != 0 {
				lines = append(lines, indent+yamlKey(key)+":")
				lines = append(lines, yamlSequenceLines(childSlice, depth)...)
				continue
			}
			lines = append(lines, indent+yamlKey(key)+": "+yamlScalar(child))
		}
		return lines
	case []any:
		return yamlSequenceLines(v, depth)
	default:
		return []string{indent + yamlScalar(value)}
	}
}

func yamlSequenceLines(values []any, depth int) []string {
	indent := strings.Repeat("  ", depth)
	lines := make([]string, 0, len(values))
	for _, value := range values {
		if childMap, ok := value.(map[string]any); ok {
			lines = append(lines, indent+"- "+yamlSequenceMap(childMap))
			continue
		}
		lines = append(lines, indent+"- "+yamlScalar(value))
	}
	return lines
}

func hoconLines(m map[string]any, depth int, braces bool) []string {
	indent := strings.Repeat("    ", depth)
	capacity := len(m)
	if braces {
		capacity += 2
	}
	lines := make([]string, 0, capacity)
	if braces {
		lines = append(lines, indent+"{")
		depth++
		indent = strings.Repeat("    ", depth)
	}
	for _, key := range sortedKeys(m) {
		value := m[key]
		if child, ok := value.(map[string]any); ok {
			lines = append(lines, indent+hoconKey(key)+"={")
			lines = append(lines, hoconLines(child, depth+1, false)...)
			lines = append(lines, indent+"}")
			continue
		}
		lines = append(lines, indent+hoconKey(key)+"="+hoconScalar(value))
	}
	if braces {
		lines = append(lines, strings.Repeat("    ", depth-1)+"}")
	}
	return lines
}

func yamlKey(value string) string {
	if isPlainOutputKey(value, true) && isPlainYAMLKey(value) {
		return value
	}
	return quoteOutputString(value)
}

func hoconKey(value string) string {
	if value != "include" && isPlainOutputKey(value, false) {
		return value
	}
	return quoteOutputString(value)
}

func isPlainOutputKey(value string, allowDot bool) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			continue
		}
		if allowDot && r == '.' {
			continue
		}
		return false
	}
	return true
}

func isPlainYAMLKey(value string) bool {
	switch strings.ToLower(value) {
	case "true", "false", "null", "~", "yes", "no", "on", "off", "y", "n", ".nan", ".inf", "-.inf", "-", "---", "...":
		return false
	}
	_, err := strconv.ParseFloat(value, 64)
	return err != nil && !yamlResolverRetypes(value)
}

func quoteOutputString(value string) string {
	encoded, _ := json.Marshal(value) // json.Marshal cannot fail for a concrete string.
	return string(encoded)
}

func hoconScalar(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case queryPlaceholder:
		return ""
	case string:
		if !isPlainHOCONString(v) {
			return quoteOutputString(v)
		}
		return v
	case int:
		return strconv.Itoa(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case map[string]any:
		return strings.Join(hoconLines(v, 0, true), "\n")
	case []any:
		return hoconArray(v)
	case []string:
		return hoconStringArray(v)
	case []int:
		return hoconIntArray(v)
	default:
		return fmt.Sprint(v)
	}
}

func hoconArray(values []any) string {
	items := make([]string, 0, len(values))
	for _, value := range values {
		items = append(items, hoconArrayScalar(value))
	}
	return "[" + strings.Join(items, ",") + "]"
}

func hoconStringArray(values []string) string {
	items := make([]string, 0, len(values))
	for _, value := range values {
		items = append(items, quoteOutputString(value))
	}
	return "[" + strings.Join(items, ",") + "]"
}

func hoconIntArray(values []int) string {
	items := make([]string, 0, len(values))
	for _, value := range values {
		items = append(items, strconv.Itoa(value))
	}
	return "[" + strings.Join(items, ",") + "]"
}

func hoconArrayScalar(value any) string {
	if s, ok := value.(string); ok {
		return quoteOutputString(s)
	}
	return hoconScalar(value)
}

func yamlScalar(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case queryPlaceholder:
		return strconv.Quote("")
	case string:
		if v == "true" || v == "false" {
			return "'" + v + "'"
		}
		if isPlainYAMLString(v) {
			return v
		}
		return strconv.Quote(v)
	case int:
		return strconv.Itoa(v)
	case float32:
		return yamlFloat(float64(v), 32)
	case float64:
		return yamlFloat(v, 64)
	case time.Time:
		if v.Location() == time.UTC && v.Equal(v.Truncate(24*time.Hour)) {
			return v.Format(time.DateOnly)
		}
		return v.Format(time.RFC3339Nano)
	case bool:
		return strconv.FormatBool(v)
	case map[string]any:
		return yamlInlineMap(v)
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			parts = append(parts, yamlScalar(item))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []string:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			parts = append(parts, yamlScalar(item))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []int:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			parts = append(parts, strconv.Itoa(item))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return fmt.Sprint(v)
	}
}

func yamlFloat(value float64, bits int) string {
	switch {
	case math.IsNaN(value):
		return ".nan"
	case math.IsInf(value, 1):
		return ".inf"
	case math.IsInf(value, -1):
		return "-.inf"
	}
	text := strconv.FormatFloat(value, 'f', -1, bits)
	if !strings.Contains(text, ".") {
		return text + ".0"
	}
	return text
}

func isPlainHOCONString(value string) bool {
	switch value {
	case "", "true", "false", "null":
		return false
	}
	if strings.Contains(value, "_") {
		return false
	}
	// Ruby HOCON accepts decimal forms such as 01 and 1. that JSON rejects.
	first := value[0]
	if (first == '-' || first >= '0' && first <= '9') && !strings.ContainsAny(value, "xX") {
		if _, err := strconv.ParseFloat(value, 64); err == nil || errors.Is(err, strconv.ErrRange) {
			return false
		}
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func yamlInlineMap(value map[string]any) string {
	return "{" + yamlInlineMapContents(value) + "}"
}

func yamlSequenceMap(value map[string]any) string {
	if len(value) == 1 {
		return yamlInlineMapContents(value)
	}
	return yamlInlineMap(value)
}

func yamlInlineMapContents(value map[string]any) string {
	parts := make([]string, 0, len(value))
	for _, key := range sortedKeys(value) {
		parts = append(parts, yamlKey(key)+": "+yamlScalar(value[key]))
	}
	return strings.Join(parts, ", ")
}

func isPlainYAMLString(value string) bool {
	if value == "" || strings.TrimSpace(value) != value || value == "-" || strings.HasPrefix(value, "- ") {
		return false
	}
	if needsQuotedYAMLString(value) {
		return false
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == ' ' || r == '/' {
			continue
		}
		return false
	}
	return !yamlResolverRetypes(value)
}

// yamlResolverRetypes reports whether supported YAML parsers can read the
// plain scalar as a non-string.
// Package versions exercise every shape: "36" (Integer), "43_1" (Integer 431 —
// underscores are YAML 1.1 digit separators), "0x1F"/"0755" (hex/octal), and
// "2026-05-14" (Date, which even raises under Psych safe_load). Verified
// against Ruby 3.4 Psych; such values must be quoted or consumers corrupt them.
func yamlResolverRetypes(value string) bool {
	digits := strings.TrimPrefix(strings.ReplaceAll(value, "_", ""), "-")
	if digits != "" {
		if _, err := strconv.ParseInt(digits, 0, 64); err == nil {
			return true
		}
		allDigits := true
		for _, r := range digits {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return true // digit strings beyond int64 still parse as Integer (bignum)
		}
		if strings.ContainsAny(digits, "eE") {
			if _, err := strconv.ParseFloat(digits, 64); err == nil || errors.Is(err, strconv.ErrRange) {
				return true
			}
		}
	}
	return yamlDateShaped(value)
}

// yamlDateShaped matches the YAML 1.1 date scalar (yyyy-mm-dd); datetime forms
// contain ':' and are already forced into quotes by needsQuotedYAMLString.
func yamlDateShaped(value string) bool {
	parts := strings.Split(value, "-")
	if len(parts) != 3 || len(parts[0]) != 4 || len(parts[1]) < 1 || len(parts[1]) > 2 || len(parts[2]) < 1 || len(parts[2]) > 2 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func needsQuotedYAMLString(value string) bool {
	if strings.ContainsAny(value, "yYnN:") {
		return true
	}
	for _, marker := range []string{"True", "TRUE", "False", "FALSE", "On", "ON", "Off", "OFF", "off"} {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}

// legacyKeyPalette cycles per nesting depth when key coloring is enabled:
// cyan, yellow, green, magenta, blue.
var legacyKeyPalette = [...]string{"\x1b[36m", "\x1b[33m", "\x1b[32m", "\x1b[35m", "\x1b[34m"}

const legacyKeyColorReset = "\x1b[0m"

// The regexes below transliterate Ruby Facter's LegacyFactFormatter gsub
// pipeline (lib/facter/framework/formatters/legacy_fact_formatter.rb).
var (
	// Empty-line removal after stripping the enclosing braces (Ruby /^$\n/).
	legacyEmptyLineRE = regexp.MustCompile(`(?m)^\n`)
	// Multi-query top-level string unquote (Ruby /^(\S*) => "(.*)"/).
	legacyTopLevelStringRE = regexp.MustCompile(`(?m)^(\S*) => "(.*)"`)
	// Single-query whole-result unquote (Ruby /^"(.*)"/).
	legacySingleQueryQuoteRE = regexp.MustCompile(`(?m)^"(.*)"`)
)

// legacyCollectionText renders the full-output and multi-query map through
// Ruby's format_for_no_query pipeline.
func legacyCollectionText(value map[string]any, colorize bool) string {
	pretty := hashToFacterFormat(value, colorize, -1)
	pretty = removeEnclosingAccolades(pretty)
	pretty = removeCommaAndQuotation(pretty)
	return handleNewlines(pretty)
}

// legacySingleQueryText renders one queried value through Ruby's
// format_for_single_user_query: plain strings print raw, nil prints nothing,
// and structures keep their enclosing braces, nested commas, and quotes.
func legacySingleQueryText(value any, colorize bool) string {
	if s, ok := value.(string); ok {
		return s
	}
	if value == nil {
		return ""
	}
	pretty := hashToFacterFormat(value, colorize, 0)
	return legacySingleQueryQuoteRE.ReplaceAllString(pretty, "$1")
}

// hashToFacterFormat is Ruby's hash_to_facter_format: 2-space-indented JSON,
// then in order `": ` => `" => `, per-line greedy key unquote, and doubled
// backslash collapse. depthShift adjusts the colored key depth for pipelines
// that de-indent the output afterwards.
func hashToFacterFormat(value any, colorize bool, depthShift int) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return fmt.Sprint(value)
	}
	pretty := strings.TrimSuffix(buf.String(), "\n")
	pretty = strings.ReplaceAll(pretty, `": `, `" => `)
	pretty = rewriteLegacyKeys(pretty, colorize, depthShift)
	return strings.ReplaceAll(pretty, `\\`, `\`)
}

// rewriteLegacyKeys strips the JSON quotes around keys (Ruby's greedy
// /"(.*)"\ =>/ per line) and, when colorize is set, wraps each key in the
// palette color for its nesting depth (indentation/2 plus depthShift).
func rewriteLegacyKeys(pretty string, colorize bool, depthShift int) string {
	const marker = `" =>`
	var out strings.Builder
	out.Grow(len(pretty))
	for line := range strings.Lines(pretty) {
		first := strings.IndexByte(line, '"')
		last := strings.LastIndex(line, marker)
		if first < 0 || last <= first {
			out.WriteString(line)
			continue
		}
		out.WriteString(line[:first])
		if colorize {
			depth := max(0, legacyIndentWidth(line)/2+depthShift)
			out.WriteString(legacyKeyPalette[depth%len(legacyKeyPalette)])
		}
		out.WriteString(line[first+1 : last])
		if colorize {
			out.WriteString(legacyKeyColorReset)
		}
		out.WriteString(line[last+1:])
	}
	return out.String()
}

func legacyIndentWidth(line string) int {
	width := 0
	for width < len(line) && line[width] == ' ' {
		width++
	}
	return width
}

// removeEnclosingAccolades is Ruby's remove_enclosing_accolades: strip the
// first and last character (the enclosing braces), drop empty lines, de-indent
// every line by exactly two whitespace characters, and drop the comma after a
// top-level closing brace.
func removeEnclosingAccolades(pretty string) string {
	if len(pretty) < 2 {
		return ""
	}
	pretty = pretty[1 : len(pretty)-1]
	pretty = legacyEmptyLineRE.ReplaceAllString(pretty, "")
	lines := strings.Split(pretty, "\n")
	for i, line := range lines {
		if len(line) >= 2 && isLegacySpace(line[0]) && isLegacySpace(line[1]) {
			line = line[2:]
		}
		if strings.HasPrefix(line, "},") {
			line = "}" + line[2:]
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

// removeCommaAndQuotation is Ruby's remove_comma_and_quotation: on lines that
// do not start with whitespace, strip the trailing comma and every unescaped
// double quote, then unescape the remaining quotes. Ruby's split("\n") drops
// trailing empty lines, so the result carries no trailing newline.
func removeCommaAndQuotation(pretty string) string {
	lines := strings.Split(pretty, "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		if len(line) > 0 && isLegacySpace(line[0]) {
			continue
		}
		lines[i] = stripCommaAndUnescapedQuotes(line)
	}
	return strings.Join(lines, "\n")
}

// stripCommaAndUnescapedQuotes mirrors Ruby's
// gsub(/,$|(?<!\\)"/, ”).gsub('\\"', '"'): Go regexp has no lookbehind, so the
// quote stripping keeps quotes whose preceding byte in the original line is a
// backslash, then rewrites those `\"` sequences to bare quotes.
func stripCommaAndUnescapedQuotes(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == ',' && i == len(line)-1 {
			continue
		}
		if c == '"' && (i == 0 || line[i-1] != '\\') {
			continue
		}
		b.WriteByte(c)
	}
	return strings.ReplaceAll(b.String(), `\"`, `"`)
}

// handleNewlines is Ruby's handle_newlines: the literal two-character
// sequence \n becomes a real newline across the whole output.
func handleNewlines(pretty string) string {
	return strings.ReplaceAll(pretty, `\n`, "\n")
}

// isLegacySpace matches Ruby's regex \s class (ASCII whitespace).
func isLegacySpace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}
