package engine

import (
	"reflect"
	"slices"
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
