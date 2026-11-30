package facts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestMakeDistChecksumsCoverSelectedArchives(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("release packaging uses a POSIX shell and GNU Make")
	}
	for _, tool := range []string{"make", "tar", "zip"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	if _, err := exec.LookPath("sha256sum"); err != nil {
		if _, err := exec.LookPath("shasum"); err != nil {
			t.Skip("no SHA-256 checksum command")
		}
	}
	builder := filepath.Join(t.TempDir(), "build-fixture")
	script := `#!/bin/sh
if [ "$GOOS" = "$FACTS_DIST_TEST_FAIL_OS" ]; then
	exit 1
fi
while [ "$#" -gt 1 ]; do
	if [ "$1" = "-o" ]; then
		printf '%s\n' "$GOOS/$GOARCH" > "$2"
		exit $?
	fi
	shift
done
exit 1
`
	if err := os.WriteFile(builder, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	dist := func(t *testing.T, dir, targets string) ([]byte, error) {
		t.Helper()
		return exec.CommandContext(t.Context(), "make", "dist", "VERSION=fixture",
			"GO="+builder, "DIST_DIR="+dir, "DIST_TARGETS="+targets).CombinedOutput()
	}
	check := func(t *testing.T, dir, target, archive string) {
		t.Helper()
		if out, err := dist(t, dir, target); err != nil {
			t.Fatalf("make dist (%s): %v\n%s", target, err, out)
		}
		data, err := os.ReadFile(filepath.Join(dir, archive))
		if err != nil {
			t.Fatal(err)
		}
		manifest, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Fields(string(manifest))
		want := []string{fmt.Sprintf("%x", sha256.Sum256(data)), archive}
		if !slices.Equal(got, want) {
			t.Errorf("SHA256SUMS = %v, want %v", got, want)
		}
	}

	t.Run("busy output", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, ".facts-release.lock"), 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := filepath.Join(dir, "SHA256SUMS")
		if err := os.WriteFile(manifest, []byte("active publisher"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := dist(t, dir, "linux/amd64"); err == nil {
			t.Error("second publisher succeeded")
		}
		if data, err := os.ReadFile(manifest); err != nil || string(data) != "active publisher" {
			t.Fatalf("active publisher's manifest changed: %q, %v", data, err)
		}
	})
	t.Run("literal cleanup paths", func(t *testing.T) {
		work := t.TempDir()
		makefile, err := filepath.Abs("Makefile")
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(work, "release output")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		sentinel := filepath.Join(work, "release")
		selected := filepath.Join(dir, "facts-fixture-v1-linux-amd64.tar.gz")
		other := filepath.Join(dir, "facts-other-linux-amd64.tar.gz")
		manifest := filepath.Join(dir, "SHA256SUMS")
		for _, file := range []string{sentinel, selected, other, manifest} {
			if err := os.WriteFile(file, []byte("fixture"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.CommandContext(t.Context(), "make", "-f", makefile, "clean", "DIST_DIR="+dir, "VERSION=fixture-v1")
		cmd.Dir = work
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("clean: %v %s", err, out)
		}
		for _, file := range []string{sentinel, other} {
			if _, err := os.Stat(file); err != nil {
				t.Errorf("unrelated file lost: %v", err)
			}
		}
		for _, file := range []string{selected, manifest} {
			if _, err := os.Stat(file); !os.IsNotExist(err) {
				t.Errorf("%s remains after clean: %v", filepath.Base(file), err)
			}
		}
	})

	const linux = "facts-fixture-linux-amd64.tar.gz"
	const windows = "facts-fixture-windows-amd64.zip"
	t.Run("Linux only", func(t *testing.T) { check(t, t.TempDir(), "linux/amd64", linux) })
	t.Run("Windows only", func(t *testing.T) { check(t, t.TempDir(), "windows/amd64", windows) })
	t.Run("reuse", func(t *testing.T) {
		dir := t.TempDir()
		if out, err := dist(t, dir, "linux/amd64 windows/amd64"); err != nil {
			t.Fatalf("initial distribution: %v\n%s", err, out)
		}
		check(t, dir, "windows/amd64", windows)
		if _, err := os.Stat(filepath.Join(dir, linux)); err != nil {
			t.Fatalf("existing Linux archive: %v", err)
		}
		t.Setenv("FACTS_DIST_TEST_FAIL_OS", "windows")
		if _, err := dist(t, dir, "linux/amd64 windows/amd64"); err == nil {
			t.Fatal("distribution succeeded after a failed build")
		}
		if _, err := os.Stat(filepath.Join(dir, "SHA256SUMS")); !os.IsNotExist(err) {
			t.Errorf("checksum manifest after failed build: %v, want absent", err)
		}
	})
}

type releaseWorkflowStep struct {
	Name string
	Run  string
	With map[string]string
	Env  map[string]string
}

type releaseWorkflowJob struct {
	Needs yaml.Node
	Uses  string
	With  map[string]string
	Steps []releaseWorkflowStep
	If    string
}

func readWorkflowJobs(t *testing.T, path string) map[string]releaseWorkflowJob {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]releaseWorkflowJob
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	return workflow.Jobs
}

func workflowNeeds(t *testing.T, job releaseWorkflowJob) []string {
	t.Helper()
	if job.Needs.Kind == yaml.ScalarNode {
		return []string{job.Needs.Value}
	}
	var needs []string
	if err := job.Needs.Decode(&needs); err != nil {
		t.Fatal(err)
	}
	return needs
}

func TestReleaseWorkflow_usesOneCommitAndRequiresNativeSuccess(t *testing.T) {
	release := readWorkflowJobs(t, ".github/workflows/release.yaml")
	validation := readWorkflowJobs(t, ".github/workflows/unit_tests.yaml")
	native, dist, tap := release["native"], release["dist"], release["bump-tap"]
	const releaseSHA = "${{ needs.release_ref.outputs.commit }}"
	if native.Uses != "./.github/workflows/unit_tests.yaml" || native.With["commit"] != releaseSHA ||
		!slices.Contains(workflowNeeds(t, native), "release_ref") {
		t.Fatal("native validation must receive the pinned release commit")
	}
	if fails := !slices.Contains(workflowNeeds(t, dist), "native") ||
		!slices.Contains(workflowNeeds(t, dist), "release_ref") ||
		!slices.Contains(workflowNeeds(t, tap), "dist"); fails {
		t.Fatal("publication must depend on native checks and the tap must depend on publication")
	}
	if len(dist.Steps) == 0 || dist.Steps[0].With["ref"] != releaseSHA {
		t.Fatal("artifact checkout must use the validated commit")
	}
	gate := validation["release_gate"]
	needs := workflowNeeds(t, gate)
	for name, job := range validation {
		if name == "release_gate" {
			continue
		}
		if !slices.Contains(needs, name) || len(job.Steps) == 0 || job.Steps[0].With["ref"] != "${{ inputs.commit || github.sha }}" {
			t.Errorf("native job %q must gate releases and check out the validated commit", name)
		}
	}

	if runtime.GOOS == "windows" {
		t.Skip("shell fixtures run on Unix")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("shell fixture requires bash")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("native gate fixture requires Python")
	}
	if len(gate.Steps) != 1 || gate.Steps[0].Run == "" {
		t.Fatal("missing native gate check")
	}
	results := make(map[string]map[string]string, len(needs))
	for _, name := range needs {
		results[name] = map[string]string{"result": "success"}
	}
	for _, status := range []string{"success", "failure", "cancelled", "skipped", "pending", "missing"} {
		t.Run(status, func(t *testing.T) {
			if status == "missing" {
				delete(results, needs[0])
			} else {
				results[needs[0]] = map[string]string{"result": status}
			}
			data, err := json.Marshal(results)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), bash, "-c", gate.Steps[0].Run)
			cmd.Env = append(os.Environ(), "NATIVE_RESULTS="+string(data))
			if out, err := cmd.CombinedOutput(); (err == nil) != (status == "success") {
				t.Errorf("gate with %s returned %v, %s", status, err, out)
			}
		})
	}
	for _, step := range dist.Steps {
		if step.Name != "Build dist matrix" {
			continue
		}
		bin := t.TempDir()
		head := strings.Repeat("a", 40)
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nprintf '%s\\n' "+head+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, "make"), []byte("#!/bin/sh\nprintf 'build requested\\n'\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		for _, sha := range []string{head, strings.Repeat("0", 40)} {
			cmd := exec.CommandContext(t.Context(), bash, "-c", step.Run)
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"RELEASE_COMMIT="+sha, "RELEASE_VERSION=fixture")
			wantBuild := sha != strings.Repeat("0", 40)
			if out, err := cmd.CombinedOutput(); (err == nil) != wantBuild || strings.Contains(string(out), "build requested") != wantBuild {
				t.Errorf("build allowed = %t, output %q, error %v", wantBuild, out, err)
			}
		}
		return
	}
	t.Fatal("missing artifact build step")
}

func TestReleaseWorkflow_requiresLinuxWorkloadsForThePinnedCommit(t *testing.T) {
	release := readWorkflowJobs(t, ".github/workflows/release.yaml")
	workloads := readWorkflowJobs(t, ".github/workflows/integration_tests.yaml")
	caller := release["linux_workloads"]
	if caller.Uses != "./.github/workflows/integration_tests.yaml" ||
		caller.With["commit"] != "${{ needs.release_ref.outputs.commit }}" ||
		!slices.Contains(workflowNeeds(t, caller), "release_ref") {
		t.Fatal("Linux workloads must receive the resolved release commit")
	}
	dist := release["dist"]
	if !slices.Contains(workflowNeeds(t, dist), "linux_workloads") || dist.If != "" {
		t.Fatal("artifact publication must require successful Linux workloads")
	}
	gate := workloads["release_gate"]
	needs := workflowNeeds(t, gate)
	if gate.If != "${{ always() && inputs.commit != '' }}" || len(gate.Steps) != 1 || gate.Steps[0].Run == "" {
		t.Fatal("the release workload gate must always inspect its job results on release calls")
	}
	step := gate.Steps[0]
	for name, env := range map[string]string{"linux_container_tests": "CONTAINER_RESULT", "linux_distro_fact_tests": "DISTRO_RESULT"} {
		job := workloads[name]
		if !slices.Contains(needs, name) || step.Env[env] != "${{ needs."+name+".result }}" ||
			len(job.Steps) == 0 || job.Steps[0].With["ref"] != "${{ inputs.commit || github.sha }}" {
			t.Errorf("workload job %q must check out the pinned commit and gate publication", name)
		}
	}

	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("workload gate execution needs a POSIX shell")
	}
	for _, test := range []struct {
		container, distro string
		wantSuccess       bool
	}{
		{"success", "success", true},
		{"failure", "success", false},
		{"success", "cancelled", false},
		{"skipped", "success", false},
		{"success", "", false},
	} {
		cmd := exec.CommandContext(t.Context(), sh, "-ec", step.Run)
		cmd.Env = append(os.Environ(), "CONTAINER_RESULT="+test.container, "DISTRO_RESULT="+test.distro)
		if out, err := cmd.CombinedOutput(); (err == nil) != test.wantSuccess {
			t.Errorf("gate for %q and %q returned %v, %s", test.container, test.distro, err, out)
		}
	}
}
