package facts

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type releaseWorkflowStep struct {
	Name string
	Run  string
	With map[string]string
}

type releaseWorkflowJob struct {
	Needs yaml.Node
	Uses  string
	With  map[string]string
	Steps []releaseWorkflowStep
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
