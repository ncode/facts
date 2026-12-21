package app

// Output-contract scenarios migrated from the root package's facter_test.go
// ahead of the Ruby-compat API removal (openspec change
// introduce-facts-library-api, task 1.2). Each test pins current `facter` CLI
// behavior through Run; see
// openspec/changes/introduce-facts-library-api/test-migration-map.md for the
// scenario-by-scenario mapping. Where the deleted Resolve(string) API behaved
// differently from the CLI, the CLI behavior is the surviving contract and the
// divergence is noted on the test.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ncode/facts/internal/engine"
	"gopkg.in/yaml.v3"
)

// Legacy aliases are removed entirely: an explicitly queried alias behaves
// exactly like any other missing fact — empty output and exit 0, or a
// missing-fact error under --strict (openspec change remove-legacy-facts).
func TestRun_queriedLegacyAliasIsAnOrdinaryMissingFact(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"operatingsystem"}); err != nil {
		t.Fatalf("Run(operatingsystem) err = %v, want nil", err)
	}
	if got := stdout.String(); got != "" {
		t.Fatalf("stdout = %q, want empty for removed legacy alias", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRun_strictQueriedLegacyAliasIsMissing(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := runForTest(&stdout, &stderr, []string{"--strict", "operatingsystem"})
	status, ok := err.(ExitStatus)
	if !ok {
		t.Fatalf("Run() err = %T %[1]v, want ExitStatus", err)
	}
	if status.Code() != 1 {
		t.Fatalf("exit status = %d, want 1", status.Code())
	}
	if !strings.Contains(stderr.String(), `fact "operatingsystem" does not exist.`) {
		t.Fatalf("stderr = %q, want missing-fact error for operatingsystem", stderr.String())
	}
}

func TestRun_queriedNilExternalFactRendersJSONNull(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "nil.yaml"), []byte("nil_fact: null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--json", "nil_fact"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %q: %v", stdout.String(), err)
	}
	if value, ok := got["nil_fact"]; !ok || value != nil {
		t.Fatalf("stdout = %q, want nil_fact null", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

// At the CLI boundary a fact that resolves to nil is reported missing under
// strict mode, matching Ruby's nil-resolution-means-no-value semantics.
func TestRun_strictQueriedNilExternalFactIsMissing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "nil.yaml"), []byte("nil_fact: null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	err := runForTest(&stdout, &stderr, []string{"--strict", "--external-dir", dir, "--json", "nil_fact"})
	status, ok := err.(ExitStatus)
	if !ok {
		t.Fatalf("Run() err = %T %[1]v, want ExitStatus", err)
	}
	if status.Code() != 1 {
		t.Fatalf("Run() status = %d, want 1", status.Code())
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %q: %v", stdout.String(), err)
	}
	if value, ok := got["nil_fact"]; !ok || value != nil {
		t.Fatalf("stdout = %q, want nil_fact null", stdout.String())
	}
	if got, want := stderr.String(), "ERROR Facts - fact \"nil_fact\" does not exist.\n"; got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

func TestRun_nilExternalOverrideUsesStrictMissingContract(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"a.json": `{"audit_override":null}`,
		"b.json": `{"audit_override":{"child":"lower"}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range [][]string{nil, {"--force-dot-resolution"}} {
		args := append([]string{"--external-dir", dir, "--no-cache", "--json", "--disable", "packages"}, mode...)
		var stdout, stderr bytes.Buffer
		if err := runForTest(&stdout, &stderr, args); err != nil {
			t.Fatal(err)
		}
		var full map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &full); err != nil {
			t.Fatal(err)
		}
		if _, ok := full["audit_override"]; ok {
			t.Error("full output should omit the nil winner")
		}
		stdout.Reset()
		stderr.Reset()
		err := runForTest(&stdout, &stderr, append(args, "--strict", "audit_override", "audit_override.child"))
		if status, ok := err.(ExitStatus); !ok || status.Code() != 1 || !strings.Contains(stderr.String(), "audit_override.child") {
			t.Errorf("strict status = %v and diagnostic = %q", err, stderr.String())
		}
		var selected map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &selected); err != nil {
			t.Fatal(err)
		}
		if len(selected) != 2 || selected["audit_override"] != nil || selected["audit_override.child"] != nil {
			t.Errorf("strict selected values = %#v", selected)
		}
	}
}

func TestRun_machineFormatsPreserveEmptyCollectionsAndNullSlots(t *testing.T) {
	dir := t.TempDir()
	data := `{"audit_shapes":{"empty_map":{},"empty_list":[],"2026-01-01":"date key","items":["masked",null,"kept"]}}`
	if err := os.WriteFile(filepath.Join(dir, "shapes.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--external-dir", dir, "--no-cache", "--disable", "packages,audit_shapes.items.0"}
	for _, queries := range [][]string{nil, {"audit_shapes"}, {"audit_shapes", "facterversion"}} {
		t.Run(fmt.Sprint(queries), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := runForTest(&stdout, &stderr, append(append([]string{"--yaml"}, args...), queries...)); err != nil {
				t.Fatal(err)
			}
			var output map[string]any
			if err := yaml.Unmarshal(stdout.Bytes(), &output); err != nil {
				t.Fatal(err)
			}
			shape, ok := output["audit_shapes"].(map[string]any)
			if !ok || shape["2026-01-01"] != "date key" {
				t.Fatalf("YAML shape = %#v", output["audit_shapes"])
			}
			if v, ok := shape["empty_map"].(map[string]any); !ok || len(v) != 0 {
				t.Errorf("YAML empty map = %#v", shape["empty_map"])
			}
			if v, ok := shape["empty_list"].([]any); !ok || len(v) != 0 {
				t.Errorf("YAML empty list = %#v", shape["empty_list"])
			}
			if v, ok := shape["items"].([]any); !ok || len(v) != 3 || v[0] != nil || v[1] != nil || v[2] != "kept" {
				t.Errorf("YAML items = %#v", shape["items"])
			}
			stdout.Reset()
			if err := runForTest(&stdout, &stderr, append(append([]string{"--hocon"}, args...), queries...)); err != nil {
				t.Fatal(err)
			}
			out := stdout.String()
			if !strings.Contains(out, "empty_map={") || !strings.Contains(out, "empty_list=[]") ||
				!strings.Contains(out, `items=[null,null,"kept"]`) {
				t.Error("HOCON did not preserve empty collections and null positions")
			}
		})
	}
}

func TestRun_invalidExternalArrayIndexQueriesPrintNothing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "arr.yaml"), []byte("arr_fact:\n  - x\n  - y\n  - z\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, query := range []string{"arr_fact.3", "arr_fact.abc", "arr_fact.-1"} {
		var stdout, stderr bytes.Buffer
		if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, query}); err != nil {
			t.Fatalf("Run(%s) err = %v", query, err)
		}
		if got := stdout.String(); got != "" {
			t.Fatalf("Run(%s) stdout = %q, want empty", query, got)
		}
		if stderr.Len() != 0 {
			t.Fatalf("Run(%s) stderr = %q, want empty", query, stderr.String())
		}
	}
}

func TestRun_partialDottedExternalFactQueryRequiresForceDotResolution(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dotted.txt"), []byte("a.b.c=custom\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "a.b"}); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "" {
		t.Fatalf("stdout = %q, want empty output with default dot resolution", got)
	}

	stdout.Reset()
	stderr.Reset()
	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--force-dot-resolution", "a.b"}); err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), "{\n  c => \"custom\"\n}\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

// The deleted Resolve(string) API permuted options found after positional
// queries; the CLI does not: flag parsing stops at the first query and later
// option-like tokens are treated as fact queries.
func TestRun_trailingOptionTokensAreTreatedAsQueries(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--json", "os.name", "--timing", "kernel"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %q: %v", stdout.String(), err)
	}
	if got["os.name"] == nil {
		t.Fatalf("stdout = %q, want resolved os.name", stdout.String())
	}
	if got["kernel"] == nil {
		t.Fatalf("stdout = %q, want resolved kernel", stdout.String())
	}
	if value, ok := got["--timing"]; !ok || value != nil {
		t.Fatalf("stdout = %q, want trailing --timing treated as missing-fact query", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunDefaultDirectoryOverrides(t *testing.T) {
	native, compat := t.TempDir(), t.TempDir()
	defaults := engine.DiscoveryDefaults{ExternalFactDirs: []string{native, compat}}
	t.Setenv("FACTS_site_env", "environment")
	for dir, data := range map[string]string{
		native: "region=native\ntimezone=native\nsite_env=native\n",
		compat: "region=compat\ntimezone=compat\nsite_env=compat\nsite_only=kept\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "site.txt"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name, config, timezone, region string
		explicit                       bool
	}{
		{"default", "", "compat", "compat", false},
		{"empty", "global: { allow-facter-overrides: [] }", "native", "native", false},
		{"selective", `global: { allow-facter-overrides: ["timezone"] }`, "compat", "native", false},
		{"multiple", `global: { allow-facter-overrides: ["region", "timezone"] }`, "compat", "compat", false},
		{"explicit", "global: { allow-facter-overrides: [] }", "compat", "compat", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "facts.conf")
			if err := os.WriteFile(path, []byte(tt.config), 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"--config", path, "--json", "--no-cache"}
			if tt.explicit {
				args = append(args, "--external-dir", native, "--external-dir", compat)
			}
			var stdout, stderr bytes.Buffer
			if err := runWithDefaults(&stdout, &stderr, append(args, "region", "timezone", "site_env", "site_only"), defaults); err != nil {
				t.Fatalf("%v: %s", err, stderr.String())
			}
			var got map[string]string
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got["timezone"] != tt.timezone || got["region"] != tt.region || got["site_env"] != "environment" || got["site_only"] != "kept" {
				t.Fatalf("got %v, want timezone=%s, region=%s, site_env=environment, site_only=kept", got, tt.timezone, tt.region)
			}
		})
	}
}

func TestRun_configExternalDirLoadsExternalFacts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), []byte("site_location=lab\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "facter.conf")
	conf := "global : {\n  external-dir : [ \"" + dir + "\" ],\n}\n"
	if err := os.WriteFile(configPath, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--config", configPath, "site_location"}); err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), "lab\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

// The retired custom-fact config keys load like any other unrecognized key:
// no error, no warning, no effect (ADR-0006).
func TestRun_retiredCustomFactConfigKeysAreInert(t *testing.T) {
	dir := t.TempDir()
	content := []byte("Facter.add(:site_role) do\n  setcode do\n    'web'\n  end\nend\n")
	if err := os.WriteFile(filepath.Join(dir, "site.rb"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "facter.conf")
	conf := "global : {\n  custom-dir : [ \"" + dir + "\" ],\n  no-custom-facts : true,\n  no-ruby : true,\n}\n"
	if err := os.WriteFile(configPath, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--config", configPath, "site_role"}); err != nil {
		t.Fatalf("Run() err = %v, want retired config keys ignored", err)
	}
	if got := stdout.String(); got != "" {
		t.Fatalf("stdout = %q, want configured custom-dir to have no effect", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRun_noExternalFactsSkipsEnvironmentExternalFacts(t *testing.T) {
	t.Setenv("FACTER_site_location", "lab")
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--no-external-facts", "site_location"}); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "" {
		t.Fatalf("stdout = %q, want environment external fact skipped", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRun_configNoExternalFactsSkipsEnvironmentExternalFacts(t *testing.T) {
	t.Setenv("FACTER_site_location", "lab")
	configPath := filepath.Join(t.TempDir(), "facter.conf")
	conf := "global : {\n  no-external-facts : true,\n}\n"
	if err := os.WriteFile(configPath, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--config", configPath, "site_location"}); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "" {
		t.Fatalf("stdout = %q, want environment external fact skipped", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

// FACTERLIB is no longer part of the input contract: a directory of .rb fact
// files it points at is never read (ADR-0006).
func TestRun_facterlibHasNoEffectOnDiscovery(t *testing.T) {
	dir := t.TempDir()
	content := []byte("Facter.add('site_role') do\n  setcode do\n    'web'\n  end\nend\n")
	if err := os.WriteFile(filepath.Join(dir, "site.rb"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FACTERLIB", dir)
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"site_role"}); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "" {
		t.Fatalf("stdout = %q, want FACTERLIB directory unread", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRun_rejectsUnknownLongOption(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := runForTest(&stdout, &stderr, []string{"--unknown-option", "os.name"})
	if err == nil {
		t.Fatal("Run() err = nil, want unknown option error")
	}
	if !strings.Contains(err.Error(), "unrecognised option '--unknown-option'") {
		t.Fatalf("Run() err = %q, want unrecognised --unknown-option", err)
	}
	assertUsageOutput(t, stdout.String())
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRun_warnsAndSkipsRubyExternalFact(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fact.rb")
	content := []byte("Facter.add(:rb_fact) do\n  setcode { \"x\" }\nend\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "rb_fact"}); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "" {
		t.Fatalf("stdout = %q, want Ruby external fact skipped", got)
	}
	want := "WARN Facts - Ruby fact files are not supported by the Go port; skipping " + path +
		". Rewrite it as an executable external fact (see docs/CUSTOM_FACT_MIGRATION.md).\n"
	if got := stderr.String(); got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

// With legacy facts removed there is nothing for the retired `legacy`
// blocklist group to block: the config loads without error or warning and
// discovery output is unchanged (openspec change remove-legacy-facts).
func TestRun_configBlocklistLegacyIsInert(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "facter.conf")
	conf := "facts : {\n  blocklist : [ \"legacy\" ],\n}\n"
	if err := os.WriteFile(configPath, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--config", configPath, "--json", "os.name", "kernel"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %q: %v", stdout.String(), err)
	}
	if got["os.name"] == nil || got["kernel"] == nil {
		t.Fatalf("stdout = %q, want os.name and kernel unaffected by inert legacy blocklist", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRun_queryPreservesVisibleChildCase(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"path":{"BuildID":"mixed","buildid":"lowercase"}}`)
	if err := os.WriteFile(filepath.Join(dir, "source.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	err := runForTest(&stdout, &stderr, []string{"--no-cache", "--external-dir", dir, "--json", "path.BuildID", "path.buildid"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["path.BuildID"] != "mixed" || got["path.buildid"] != "lowercase" {
		t.Errorf("queries = %#v, want both case-distinct keys", got)
	}
}

func TestRun_externalYAMLLiteralKeyWins(t *testing.T) {
	dir := t.TempDir()
	content := "path:\n  phase: literal\n  \":phase\": symbol\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 16 {
		var stdout, stderr bytes.Buffer
		if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", "path.phase"}); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(stdout.String()); got != "literal" {
			t.Fatalf("path.phase = %q, want literal", got)
		}
	}
}

func TestRun_externalYAMLMixedKeysFormatAsJSON(t *testing.T) {
	dir := t.TempDir()
	content := "path:\n  1: one\n  alpha: two\n  \":alpha\": symbol\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {"path"}} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"--external-dir", dir, "--no-cache", "--json"}, queries...)
		if err := runForTest(&stdout, &stderr, args); err != nil {
			t.Fatalf("Run(%v): %v", queries, err)
		}
		var got struct {
			Path map[string]string
		}
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Path) != 2 || got.Path["1"] != "one" || got.Path["alpha"] != "two" {
			t.Errorf("Run(%v) path = %#v, want both keys and the literal value", queries, got.Path)
		}
	}
}

func TestRun_externalYAMLMixedKeysFormatAsStructuredText(t *testing.T) {
	dir := t.TempDir()
	content := "path:\n  1: one\n  phase: ready\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", "--yaml", "path"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]string
	if err := yaml.Unmarshal(stdout.Bytes(), &got); err != nil || got["path"]["1"] != "one" || got["path"]["phase"] != "ready" {
		t.Errorf("YAML output %q decoded to %#v, %v", stdout.String(), got, err)
	}
	stdout.Reset()
	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", "--hocon", "path"}); err != nil {
		t.Fatal(err)
	}
	want := "{\n    1=one\n    phase=ready\n}\n"
	if stdout.String() != want {
		t.Errorf("HOCON output = %q, want %q", stdout.String(), want)
	}
}

func TestRun_machineFormatsReportConvertedKeyCollision(t *testing.T) {
	dir := t.TempDir()
	content := "path:\n  selected: ready\n  rows:\n    - 01: numeric\n      \"1\": string\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"--json", "--yaml", "--hocon"} {
		var stdout, stderr bytes.Buffer
		err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", format, "path"})
		if err == nil || !strings.Contains(err.Error(), `duplicate map key after string normalization: "1"`) || stdout.Len() != 0 {
			t.Errorf("%s result = %q, %v, want converted key collision and no output", format, stdout.String(), err)
		}
	}
	var stdout, stderr bytes.Buffer
	if err := Run(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", "--json", "path.selected"}); err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), "{\n  \"path.selected\": \"ready\"\n}\n"; got != want {
		t.Errorf("unaffected query = %q, want %q", got, want)
	}
}

func TestRun_hoconPreservesScalarStrings(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"path":{"switch":"true","missing":"null","ticket":"123","padded":"01","decimal":"1.","large":"2e9999","version":"4.2.1","text":"hello\u0007"},"other":"false"}`)
	if err := os.WriteFile(filepath.Join(dir, "sample.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", "--hocon", "path", "other"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`missing="null"`, `switch="true"`, `ticket="123"`, `padded="01"`, `decimal="1."`, `large="2e9999"`, `text="hello\u0007"`, `version=4.2.1`, `"other"="false"`} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("HOCON output %q does not contain %q", stdout.String(), want)
		}
	}
}

func TestRun_yamlOutputRoundTripsScalarStrings(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"path":{"version":"1e3","padded":" demo ","marker":"- field"}}`)
	if err := os.WriteFile(filepath.Join(dir, "sample.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", "--yaml", "path"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]any
	if err := yaml.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unparseable YAML: %v", err)
	}
	for name, want := range map[string]string{"version": "1e3", "padded": " demo ", "marker": "- field"} {
		if value := got["path"][name]; value != want {
			t.Errorf("YAML path.%s = %#v, want %q", name, value, want)
		}
	}
}

func TestRun_yamlPreservesNativeScalars(t *testing.T) {
	dir := t.TempDir()
	const data = "path: {reading: 3.0, zero: -0.0, unavailable: .nan, high: .inf, low: -.inf, expires: 2030-01-01, text: '3.0'}"
	if err := os.WriteFile(filepath.Join(dir, "sample.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", "--yaml", "path"}); err != nil {
		t.Fatal(err)
	}
	var values map[string]map[string]any
	if err := yaml.Unmarshal(stdout.Bytes(), &values); err != nil {
		t.Fatal(err)
	}
	got := values["path"]
	zero, zOK := got["zero"].(float64)
	nan, nOK := got["unavailable"].(float64)
	if got["reading"] != 3.0 || !zOK || zero != 0 || !math.Signbit(zero) || !nOK || !math.IsNaN(nan) ||
		got["high"] != math.Inf(1) || got["low"] != math.Inf(-1) || got["text"] != "3.0" ||
		got["expires"] != time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC) {
		t.Errorf("decoded YAML scalar types or values changed: %#v", got)
	}
}

func TestRun_hoconQuotesIncludeKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.json"), []byte(`{"path":{"include":"include","rows":[{"include":"enabled"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--no-cache", "--hocon", "path"}); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"include"=include`, `"include"=enabled`} {
		if !strings.Contains(stdout.String(), field) {
			t.Errorf("HOCON missing %s in %s", field, stdout.String())
		}
	}
}

func TestRunEscapedDot(t *testing.T) {
	dir := t.TempDir()
	data := `{"links":{"eth0.100":{"mtu":1500},"eth0":{"100":{"mtu":1400}}}}`
	if err := os.WriteFile(filepath.Join(dir, "links.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	const literal = `links.eth0\.100.mtu`
	const nested = "links.eth0.100.mtu"
	args := []string{"--external-dir", dir, "--json", "--strict", "--no-cache"}
	var out, diag bytes.Buffer
	if err := runForTest(&out, &diag, append(args, literal, nested)); err != nil {
		t.Fatalf("%v: %s", err, diag.String())
	}
	var got map[string]int
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got[literal] != 1500 || got[nested] != 1400 {
		t.Fatalf("values = %s", out.String())
	}
	conf := filepath.Join(t.TempDir(), "facts.conf")
	if err := os.WriteFile(conf, []byte(`facts = { disable = ["links.eth0\.100"] }`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{{"--disable", `links.eth0\.100`}, {"--config", conf}} {
		out.Reset()
		diag.Reset()
		err := runForTest(&out, &diag, append(append(args, flags...), "links", literal))
		status, ok := err.(ExitStatus)
		if !ok || status.Code() != 1 || !strings.Contains(diag.String(), fmt.Sprintf("%q", literal)) {
			t.Fatalf("status %v, diagnostic %s", err, diag.String())
		}
		var selected map[string]any
		if err := json.Unmarshal(out.Bytes(), &selected); err != nil {
			t.Fatal(err)
		}
		links := selected["links"].(map[string]any)
		if _, found := links["eth0.100"]; found || links["eth0"] == nil || selected[literal] != nil {
			t.Fatalf("disabled output = %v", selected)
		}
	}
}

func TestRunEscapedFlatRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "flat.json"), []byte(`{"site.links":{"mtu":1500}}`), 0600); err != nil {
		t.Fatal(err)
	}
	const root = `site\.links`
	args := []string{"--external-dir", dir, "--json", "--strict", "--no-cache"}
	var out, diag bytes.Buffer
	if err := runForTest(&out, &diag, append(args, root, root+".mtu")); err != nil {
		t.Fatalf("%v: %s", err, diag.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got[root] == nil || got[root+".mtu"] != float64(1500) {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := runForTest(&out, &diag, append(args, "--disable", root, "site.links")); err == nil || strings.Contains(out.String(), "1500") {
		t.Fatalf("%v: %s", err, out.String())
	}
}
