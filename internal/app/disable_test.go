package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRun_disableGroupMatchesCaseInsensitively(t *testing.T) {
	for _, source := range []string{"config", "environment", "flag"} {
		t.Run(source, func(t *testing.T) {
			t.Setenv("FACTS_DISABLE", "")
			config := filepath.Join(t.TempDir(), "facts.conf")
			contents := `fact-groups: { "Inventory": ["FactErVersion"] }`
			args := []string{"--config", config, "--no-external-facts", "--no-cache", "--json"}
			switch source {
			case "config":
				contents += "\nfacts: { disable: [\"Inventory\"] }"
			case "environment":
				t.Setenv("FACTS_DISABLE", "iNVENTORY")
			case "flag":
				args = append(args, "--disable", "INVENTORY")
			}
			if err := os.WriteFile(config, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if err := runForTest(&stdout, &stderr, append(args, "facterversion")); err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if v, ok := got["facterversion"]; !ok || v != nil {
				t.Errorf("facterversion = %#v, want disabled null", v)
			}
		})
	}
}

func TestRun_disableGroupPrunesCaseSensitiveChildKeys(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "facts.conf")
	if err := os.WriteFile(config, []byte(`fact-groups: {"Inventory": ["Path.BuildID"]}
facts: { disable: ["inventory"] }`), 0o600); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"path":{"BuildID":"fixture","keep":"visible"}}`)
	if err := os.WriteFile(filepath.Join(dir, "source.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	args := []string{"--config", config, "--external-dir", dir, "--no-cache", "--json", "path"}
	if err := runForTest(&stdout, &stderr, args); err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]string
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if fields := got["path"]; len(fields) != 1 || fields["keep"] != "visible" {
		t.Errorf("path = %#v, want only the enabled child", fields)
	}
}

func TestRun_disableOptionDropsNamedFacts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), []byte("alpha: 1\nbeta: 2\ngamma: 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--disable", "alpha,beta", "--json"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %q: %v", stdout.String(), err)
	}
	if _, ok := got["alpha"]; ok {
		t.Fatalf("stdout = %q, want alpha disabled by --disable", stdout.String())
	}
	if _, ok := got["beta"]; ok {
		t.Fatalf("stdout = %q, want beta disabled by --disable", stdout.String())
	}
	if got["gamma"] == nil {
		t.Fatalf("stdout = %q, want gamma resolved", stdout.String())
	}
}

func TestRun_disableOptionRepeatableAcrossFlags(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), []byte("alpha: 1\nbeta: 2\ngamma: 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--disable", "alpha", "--disable", "beta", "--json"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %q: %v", stdout.String(), err)
	}
	if _, ok := got["alpha"]; ok {
		t.Fatalf("stdout = %q, want alpha disabled by first --disable", stdout.String())
	}
	if _, ok := got["beta"]; ok {
		t.Fatalf("stdout = %q, want beta disabled by repeated --disable", stdout.String())
	}
	if got["gamma"] == nil {
		t.Fatalf("stdout = %q, want gamma resolved", stdout.String())
	}
}

func TestRun_noBlockClearsDisableOption(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), []byte("alpha: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--external-dir", dir, "--disable", "alpha", "--no-block", "--json", "alpha"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %q: %v", stdout.String(), err)
	}
	if got["alpha"] == nil {
		t.Fatalf("stdout = %q, want --no-block to clear --disable and resolve alpha", stdout.String())
	}
}

// The version fast path must fall through to full discovery when facterversion
// is disabled by an ambient source, so a disabled version query behaves like
// any other disabled fact. Pinned in the bare legacy format (the only format
// whose disabled-single-query stdout is literally empty) before the fast path
// consumes the engine disabled-union, so the reroute cannot alter fall-through.
func TestRun_facterversionDisabledByEnvFallsThrough(t *testing.T) {
	t.Setenv("FACTS_DISABLE", "facterversion")
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"facterversion"}); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty (disabled facterversion falls through)", stdout.String())
	}
	if got, want := stderr.String(), "WARN Facts - fact \"facterversion\" is disabled by FACTS_DISABLE\n"; got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

func TestRun_facterversionDisabledByFlagFallsThrough(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if err := runForTest(&stdout, &stderr, []string{"--disable", "facterversion", "facterversion"}); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty (disabled facterversion falls through)", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want no diagnostic for --disable", stderr.String())
	}
}
