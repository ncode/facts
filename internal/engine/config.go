package engine

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strings"
)

// NativeDefaultConfigPath returns the platform default facts-native
// facts.conf path, consulted before the facter-compatible default.
var NativeDefaultConfigPath = platformNativeDefaultConfigPath

// DefaultConfigPath returns the platform default facter-compatible
// facter.conf path, read when no facts-native config file exists.
var DefaultConfigPath = platformDefaultConfigPath

// Config contains the supported Facter config values loaded from a config file.
type Config struct {
	Disabled           []string
	ExternalDirs       []string
	Debug              bool
	Verbose            bool
	LogLevel           string
	NoExternalFacts    bool
	FacterOverrides    []string // nil preserves compatibility precedence, [] protects all native names
	ForceDotResolution bool
	Sequential         bool
	SequentialSet      bool
	TTLs               []FactTTL
	FactGroups         []FactGroup
}

// DefaultExternalFactDirs returns the default external fact directories:
// the facts-native locations first, then Ruby Facter's compatible locations.
// Facts found in both follow normal directory precedence.
func DefaultExternalFactDirs(windows, root bool, home, windowsDataDir string) []string {
	if windows {
		if windowsDataDir == "" {
			return nil
		}
		return []string{
			windowsDataDir + "/facts/facts.d",
			windowsDataDir + "/PuppetLabs/facter/facts.d",
		}
	}
	if root {
		return []string{
			"/etc/facts/facts.d",
			"/etc/puppetlabs/facter/facts.d",
			"/etc/facter/facts.d/",
			"/opt/puppetlabs/facter/facts.d",
		}
	}
	if home == "" {
		return nil
	}
	return []string{
		home + "/.facts/facts.d",
		home + "/.facter/facts.d",
		home + "/.puppetlabs/opt/facter/facts.d",
	}
}

// CurrentDefaultExternalFactDirs returns the default external fact
// directories (facts-native first, facter-compatible after) for the current
// process environment.
func CurrentDefaultExternalFactDirs() []string {
	return currentDefaultExternalFactDirs(runtime.GOOS, os.Geteuid(), os.Getenv)
}

func currentDefaultExternalFactDirs(goos string, euid int, getenv func(string) string) []string {
	return DefaultExternalFactDirs(
		goos == "windows",
		goos != "windows" && euid == 0,
		getenv("HOME"),
		getenv("ProgramData"),
	)
}

// FactTTL is a configured cache duration for a fact or fact group.
type FactTTL struct {
	Fact string
	TTL  string
}

// ParseConfig returns every supported value from a Facter config file.
// Diagnostics (an unreadable or invalid config file) are emitted to log; pass a
// discard logger to ignore them.
func ParseConfig(path string, log *slog.Logger) (Config, error) {
	return readConfigOptionsFile(path, log)
}

func readConfigOptionsFile(path string, log *slog.Logger) (Config, error) {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if path == "" {
		path = readableDefaultConfigPath()
		if path == "" {
			return Config{}, nil
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		log.Warn(fmt.Sprintf("Facts failed to read config file %s: %v", path, err))
		return Config{}, nil
	}
	content := stripConfigLineComments(string(data))
	if invalidConfigContent(content) {
		log.Warn(fmt.Sprintf("Facts failed to read config file %s: invalid config", path))
		return Config{}, nil
	}
	return parseConfigFields(content), nil
}

func invalidConfigContent(content string) bool {
	trimmed := strings.TrimSpace(content)
	return trimmed != "" && !strings.ContainsAny(trimmed, ":=")
}

func stripConfigLineComments(content string) string {
	var b strings.Builder
	inQuote := rune(0)
	escaped := false
	for i := 0; i < len(content); i++ {
		ch := rune(content[i])
		if inQuote != 0 {
			b.WriteByte(content[i])
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}

		if ch == '\'' || ch == '"' {
			inQuote = ch
			b.WriteByte(content[i])
			continue
		}
		if ch == '#' {
			i = skipConfigComment(content, i)
			if i < len(content) {
				b.WriteByte(content[i])
			}
			continue
		}
		if ch == '/' && i+1 < len(content) && content[i+1] == '/' {
			i = skipConfigComment(content, i)
			if i < len(content) {
				b.WriteByte(content[i])
			}
			continue
		}
		b.WriteByte(content[i])
	}
	return b.String()
}

func skipConfigComment(content string, start int) int {
	for i := start; i < len(content); i++ {
		if content[i] == '\n' {
			return i
		}
	}
	return len(content)
}

// readableDefaultConfigPath returns the first existing default config file:
// the facts-native facts.conf wins over the facter-compatible facter.conf.
// Both are parsed with identical semantics; an explicit path overrides both.
func readableDefaultConfigPath() string {
	for _, path := range []string{NativeDefaultConfigPath(), DefaultConfigPath()} {
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			continue
		}
		return path
	}
	return ""
}

func platformNativeDefaultConfigPath() string {
	return platformNativeDefaultConfigPathFor(runtime.GOOS)
}

func platformNativeDefaultConfigPathFor(goos string) string {
	if goos == "windows" {
		return "C:/ProgramData/facts/facts.conf"
	}
	return "/etc/facts/facts.conf"
}

func platformDefaultConfigPath() string {
	return platformDefaultConfigPathFor(runtime.GOOS)
}

func platformDefaultConfigPathFor(goos string) string {
	if goos == "windows" {
		return "C:/ProgramData/PuppetLabs/facter/etc/facter.conf"
	}
	return "/etc/puppetlabs/facter/facter.conf"
}

type configField struct {
	key   string
	value string
}

func parseConfigFields(content string) Config {
	var config Config
	var nativeDisabled []string
	for _, section := range configFields(configBody(strings.TrimSpace(content), '{', '}')) {
		name := strings.ToLower(section.key)
		if name != "global" && name != "cli" && name != "facts" && name != "fact-groups" {
			continue
		}
		if !strings.HasPrefix(section.value, "{") {
			continue
		}
		for _, field := range configFields(configBody(section.value, '{', '}')) {
			if name == "fact-groups" {
				config.FactGroups = append(config.FactGroups, FactGroup{Name: field.key, Facts: configValues(field.value)})
				continue
			}
			key := strings.ToLower(field.key)
			value := strings.ToLower(field.value)
			enabled := value == "true"
			switch {
			case name == "global" && key == "allow-facter-overrides" && strings.HasPrefix(field.value, "["):
				config.FacterOverrides = appendConfigValues(config.FacterOverrides, field.value)
			case (name == "facts" || name == "cli") && key == "disable" && strings.HasPrefix(field.value, "["):
				nativeDisabled = appendConfigValues(nativeDisabled, field.value)
			case (name == "facts" || name == "cli") && key == "blocklist" && strings.HasPrefix(field.value, "["):
				config.Disabled = appendConfigValues(config.Disabled, field.value)
			case name == "facts" && key == "ttls" && strings.HasPrefix(field.value, "["):
				for _, item := range configValues(field.value) {
					if strings.HasPrefix(item, "{") {
						for _, ttl := range configFields(configBody(item, '{', '}')) {
							config.TTLs = append(config.TTLs, FactTTL{Fact: ttl.key, TTL: strings.TrimSpace(configUnquote(ttl.value))})
						}
					}
				}
			case (name == "global" || name == "cli") && key == "external-dir":
				config.ExternalDirs = appendConfigValues(config.ExternalDirs, field.value)
			case (name == "global" || name == "cli") && key == "force-dot-resolution":
				config.ForceDotResolution = config.ForceDotResolution || enabled
			case (name == "global" || name == "cli") && key == "no-external-facts":
				config.NoExternalFacts = config.NoExternalFacts || enabled
			case (name == "global" || name == "cli") && key == "sequential":
				if enabled || value == "false" {
					config.Sequential, config.SequentialSet = enabled, true
				}
			case name == "cli" && key == "debug":
				config.Debug = config.Debug || enabled
			case name == "cli" && key == "verbose":
				config.Verbose = config.Verbose || enabled
			case name == "cli" && key == "log-level":
				config.LogLevel = firstConfigValue(config.LogLevel, configUnquote(field.value))
			}
		}
	}
	if nativeDisabled != nil {
		config.Disabled = nativeDisabled
	}
	for i, value := range config.Disabled {
		config.Disabled[i] = strings.ToLower(value)
	}
	return config
}

func appendConfigValues(values []string, value string) []string {
	if values == nil {
		values = []string{}
	}
	return append(values, configValues(value)...)
}

func configFields(content string) []configField {
	var fields []configField
	for rest := trimConfigSeparator(content); rest != ""; rest = trimConfigSeparator(rest) {
		end := configTokenEnd(rest, " \t\r\n:=,{}[]")
		key := configUnquote(rest[:end])
		if end == 0 {
			rest = rest[1:]
			continue
		}
		rest = strings.TrimLeft(rest[end:], " \t\r\n")
		if rest == "" || rest[0] != ':' && rest[0] != '=' {
			rest = rest[configScalarEnd(rest):]
			continue
		}
		rest = strings.TrimLeft(rest[1:], " \t\r\n")
		end = configScalarEnd(rest)
		if end > 0 {
			fields = append(fields, configField{key: key, value: strings.TrimSpace(rest[:end])})
		}
		rest = rest[end:]
	}
	return fields
}

func configValues(raw string) []string {
	if !strings.HasPrefix(raw, "[") {
		return []string{configUnquote(raw)}
	}
	var values []string
	for rest := trimConfigSeparator(configBody(raw, '[', ']')); rest != ""; rest = trimConfigSeparator(rest) {
		end := configTokenEnd(rest, " \t\r\n,{}[]")
		if end == 0 {
			rest = rest[1:]
			continue
		}
		values = append(values, configUnquote(rest[:end]))
		rest = rest[end:]
	}
	return values
}

func configBody(value string, open, close byte) string {
	if value == "" || value[0] != open {
		return value
	}
	value = value[1:]
	if len(value) != 0 && value[len(value)-1] == close {
		value = value[:len(value)-1]
	}
	return value
}

func trimConfigSeparator(s string) string {
	return strings.TrimLeft(s, " \t\r\n,")
}

func configUnquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[0] == s[len(s)-1] {
		return s[1 : len(s)-1]
	}
	return s
}

func configScalarEnd(s string) int {
	if s == "" {
		return 0
	}
	if strings.ContainsRune("[{\"'", rune(s[0])) {
		return configTokenEnd(s, "")
	}
	if i := strings.IndexAny(s, ",\n\r}]"); i >= 0 {
		return i
	}
	return len(s)
}

func configTokenEnd(s, bareSeparators string) int {
	if s == "" {
		return 0
	}
	switch s[0] {
	case '"', '\'':
		return configQuoteEnd(s)
	case '[', '{':
		depth := 1
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '"', '\'':
				i += configQuoteEnd(s[i:]) - 1
			case '[', '{':
				depth++
			case ']', '}':
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
		return len(s)
	default:
		if i := strings.IndexAny(s, bareSeparators); i >= 0 {
			return i
		}
		return len(s)
	}
}

func configQuoteEnd(s string) int {
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
		} else if s[i] == s[0] {
			return i + 1
		}
	}
	return len(s)
}

func firstConfigValue(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
