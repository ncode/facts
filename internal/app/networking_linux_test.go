package app

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
)

// Exercise the CLI inside a private network namespace so interface order,
// routes and addresses stay independent of the test machine.
func TestRun_primaryIPv4MatchesDefaultRoute(t *testing.T) {
	if scenario := os.Getenv("FACTS_TEST_NETNS_SCENARIO"); scenario != "" {
		var stdout, stderr bytes.Buffer
		if err := Run(&stdout, &stderr, []string{"--config", "/dev/null", "--no-external-facts", "--no-cache", "--json", "networking"}); err != nil {
			t.Fatal(err)
		}
		var data struct{ Networking map[string]any }
		if err := json.Unmarshal(stdout.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		values := data.Networking
		if values["primary"] != "route0" {
			t.Fatalf("primary = %v", values["primary"])
		}
		for key, want := range map[string]string{"ip": "198.51.100.10", "network": "198.51.100.0", "netmask": "255.255.255.0"} {
			got, exists := values[key]
			if scenario == "no_ipv4" {
				if exists {
					t.Errorf("%s unexpectedly present: %v", key, got)
				}
			} else if got != want {
				t.Errorf("%s = %v, want %s", key, got, want)
			}
		}
		return
	}
	if _, err := exec.LookPath("ip"); err != nil {
		t.Skip("requires iproute2")
	}
	if err := exec.CommandContext(t.Context(), "unshare", "--net", "true").Run(); err != nil {
		t.Skip("requires a private network namespace")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const fixture = `
ip link add first0 type dummy
ip link add route0 type dummy
ip link set first0 up
ip link set route0 up
ip addr add 192.0.2.10/24 dev first0
ip addr add 198.51.100.10/24 dev route0
ip route add default dev route0
FACTS_TEST_NETNS_SCENARIO=distinct "$1" -test.run '^TestRun_primaryIPv4MatchesDefaultRoute$'
ip addr flush dev first0
ip addr add 198.51.100.10/28 dev first0
FACTS_TEST_NETNS_SCENARIO=duplicate "$1" -test.run '^TestRun_primaryIPv4MatchesDefaultRoute$'
ip addr flush dev route0
ip -6 addr add 2001:db8::10/64 dev route0
ip route replace default dev route0
FACTS_TEST_NETNS_SCENARIO=no_ipv4 "$1" -test.run '^TestRun_primaryIPv4MatchesDefaultRoute$'
`
	cmd := exec.CommandContext(t.Context(), "unshare", "--net", "sh", "-eu", "-c", fixture, "fixture", exe)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("network fixture: %v\n%s", err, output)
	}
}
