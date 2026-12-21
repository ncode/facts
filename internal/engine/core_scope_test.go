package engine

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func scopedCoreFixture(t testing.TB) (*Session, *fakeHostOS) {
	t.Helper()
	host := &fakeHostOS{
		platform:        "linux",
		emptyRunDefault: true,
		files: map[string][]byte{
			"/etc/os-release":      []byte("ID=debian\nNAME=Debian\nVERSION_ID=12\n"),
			"/var/lib/dpkg/status": []byte("Package: fixture\nVersion: 1\nStatus: install ok installed\n"),
			"/proc/self/mounts":    []byte("local / ext4 rw 0 0\n"),
		},
		runOutputs: map[string]string{fakeRunKey("uname", "-r"): "6.1.0-fixture\n"},
	}
	s := NewSessionContext(t.Context())
	s.host = host
	return s, host
}

func TestCoreDiscovery_scopesKnownRootsAndSharesDependencies(t *testing.T) {
	full, fullHost := scopedCoreFixture(t)
	fullFacts := buildCoreFacts(full, nil)
	if !hostReadFileMatching(fullHost, "/var/lib/dpkg/status") || !slices.Contains(fullHost.readDirCalls, "/sys/block") {
		t.Fatal("unqueried fixture must probe packages and disks")
	}
	for _, test := range []struct {
		queries      []string
		wantPackages bool
		wantVirtual  bool
	}{
		{[]string{"os.name"}, false, false},
		{[]string{"os.name", "unknown"}, false, false},
		{[]string{"unknown.child"}, false, false},
		{[]string{"os.name", "kernel.release", "virtual", "is_virtual", "hypervisors"}, false, true},
		{[]string{"os.name", "unknown.*"}, true, true},
	} {
		s, host := scopedCoreFixture(t)
		facts := buildPlannedCoreFacts(s, nil, coreQueryRoots(test.queries), nil)
		for _, dotted := range []bool{false, true} {
			got := NewProjection(facts, dotted).selectFacts(test.queries)
			want := NewProjection(fullFacts, dotted).selectFacts(test.queries)
			if !reflect.DeepEqual(factsForQueries(got), factsForQueries(want)) {
				t.Errorf("queries %v, force dot %t: results differ from full discovery", test.queries, dotted)
			}
		}
		if hostReadFileMatching(host, "/var/lib/dpkg/status") != test.wantPackages ||
			slices.Contains(host.readDirCalls, "/sys/block") != test.wantPackages {
			t.Errorf("queries %v: package and mount probes ran unexpectedly or were omitted", test.queries)
		}
		count := 0
		for _, call := range host.runCalls {
			if call.name == "virt-what" {
				count++
			}
		}
		if count > 1 || (count == 1) != test.wantVirtual {
			t.Errorf("queries %v: virtualization probe ran %d times", test.queries, count)
		}
	}
}

func TestCoreDiscovery_missingWindowsRootSkipsProbes(t *testing.T) {
	s, host := scopedCoreFixture(t)
	host.platform = "windows"
	facts := buildPlannedCoreFacts(s, nil, coreQueryRoots([]string{"facterversion", "missing_root"}), nil)
	if len(facts) != 1 || facts[0].Name != "facterversion" {
		t.Errorf("selected %d core facts, want only facterversion", len(facts))
	}
	if len(host.runCalls)+len(host.readDirCalls)+len(host.readFileCalls)+len(host.globCalls) != 0 {
		t.Error("missing root triggered Windows probes")
	}
}

func TestCoreDiscoveryMacOSProfilerScope(t *testing.T) {
	allReports := []string{"SPHardwareDataType", "SPSoftwareDataType", "SPEthernetDataType"}
	for _, tc := range []struct {
		name        string
		queries     []string
		wantReports []string
	}{
		{"os name", []string{"os.name"}, nil},
		{"mixed roots", []string{"os.name", "unknown"}, nil},
		{"virtualization", []string{"os.name", "virtual"}, []string{"SPHardwareDataType"}},
		{"profiler", []string{"system_profiler"}, allReports},
		{"shared hardware", []string{"virtual", "system_profiler.model_identifier"}, allReports},
		{"os wildcard", []string{"os.*"}, nil},
		{"conservative wildcard", []string{"*"}, allReports},
		{"full", nil, allReports},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, host := scopedCoreFixture(t)
			host.platform = "darwin"
			host.runOutputs[fakeRunKey("system_profiler", "SPHardwareDataType")] = "Model Identifier: VMware7,1\n"
			host.runOutputs[fakeRunKey("system_profiler", "SPSoftwareDataType")] = "System Version: FixtureOS\n"
			host.runOutputs[fakeRunKey("system_profiler", "SPEthernetDataType")] = "BSD name: en0\n"
			facts := buildPlannedCoreFacts(s, nil, coreQueryRoots(tc.queries), nil)
			var reports []string
			for _, call := range host.runCalls {
				if call.name == "system_profiler" {
					reports = append(reports, call.args...)
				}
			}
			if !slices.Equal(reports, tc.wantReports) {
				t.Errorf("profiler reports = %v, want %v", reports, tc.wantReports)
			}
			tree := Collection(facts)
			if slices.Contains(tc.queries, "virtual") && tree["virtual"] != "vmware" {
				t.Errorf("virtual = %v, want vmware", tree["virtual"])
			}
			if slices.Contains(tc.wantReports, "SPSoftwareDataType") {
				want := map[string]any{"model_identifier": "VMware7,1", "system_version": "FixtureOS", "bsd_name": "en0"}
				if !reflect.DeepEqual(tree["system_profiler"], want) {
					t.Errorf("system_profiler = %v, want %v", tree["system_profiler"], want)
				}
			}
		})
	}
}

func BenchmarkCoreDiscoveryScope(b *testing.B) {
	for _, mode := range []struct {
		name    string
		queries []string
	}{
		{"all", nil},
		{"os.name", []string{"os.name"}},
	} {
		b.Run(mode.name, func(b *testing.B) {
			roots := coreQueryRoots(mode.queries)
			b.ReportAllocs()
			for b.Loop() {
				s, _ := scopedCoreFixture(b)
				buildPlannedCoreFacts(s, nil, roots, nil)
			}
		})
	}
}

func TestCoreScopeLiteralAndRootedWildcardSkipUnrelatedProbes(t *testing.T) {
	for _, tc := range []struct{ platform, query string }{
		{"darwin", "os.name"}, {"linux", "networking.hostname"}, {"darwin", "networking.hostname"}, {"linux", "os.*"},
	} {
		t.Run(tc.platform+"/"+tc.query, func(t *testing.T) {
			s, host := scopedCoreFixture(t)
			host.platform = tc.platform
			buildPlannedCoreFacts(s, nil, coreQueryRoots([]string{tc.query}), nil)
			for _, call := range host.runCalls {
				if call.name == "system_profiler" || call.name == "dhcpcd" || call.name == "ipconfig" || call.name == "virt-what" {
					t.Errorf("unrelated command %q", call.name)
				}
			}
			if hostReadFileMatching(host, "/var/lib/dpkg/status") {
				t.Fatal("unrelated package inventory")
			}
		})
	}
}

func TestWindowsScopedInventorySelectsOnlyContributingProbes(t *testing.T) {
	for _, tc := range []struct{ query, unrelated string }{
		{"packages.registry", "Get-AppxPackage"}, {"packages.appx.0.name", "Get-ItemProperty"},
		{"dmi.manufacturer", "computersystemproduct"}, {"dmi.product.uuid", "bios"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			s, h := scopedCoreFixture(t)
			h.platform = "windows"
			buildPlannedCoreFacts(s, nil, coreQueryRoots([]string{tc.query}), nil)
			if len(h.runCalls) == 0 {
				t.Fatal("requested probe was skipped")
			}
			for _, c := range h.runCalls {
				if strings.Contains(strings.ToLower(strings.Join(c.args, " ")), strings.ToLower(tc.unrelated)) {
					t.Errorf("ran unrelated probe for %s", tc.query)
				}
			}
		})
	}
}

func TestDiscoverCoreCalls(t *testing.T) {
	descriptors := slices.Clone(coreFactDescriptors)
	calls := make([]int, len(descriptors))
	for i := range descriptors {
		descriptors[i].assemble = func(*coreFactBuild) []ResolvedFact {
			calls[i]++
			return nil
		}
	}
	for _, skip := range []bool{false, true} {
		eng, err := NewEngine(EngineConfig{NoCoreFacts: skip})
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			queries []string
			root    string
		}{
			{nil, ""}, {[]string{"app_version"}, "app_version"}, {[]string{"os.name"}, "os"},
			{[]string{"os", "os.name"}, "os"}, {[]string{"os.*"}, "os"}, {[]string{"app.*"}, ""}, {[]string{"*"}, ""},
		} {
			clear(calls)
			if _, err := eng.discover(NewSessionContext(t.Context()), descriptors, tc.queries); err != nil {
				t.Fatal(err)
			}
			for i, d := range descriptors {
				want := 0
				if !skip && (tc.root == "" || slices.Contains(d.emittedRoots, tc.root)) {
					want = 1
				}
				if calls[i] != want {
					t.Errorf("skip=%v queries=%v descriptor=%s calls=%d want %d", skip, tc.queries, d.root, calls[i], want)
				}
			}
		}
	}
}
