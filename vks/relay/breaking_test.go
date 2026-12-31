package relay_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	compatibleSchema   = "syntax = \"proto3\";\npackage fixture.v1;\nmessage Fixture { string value = 1; }\n"
	incompatibleSchema = "syntax = \"proto3\";\npackage fixture.v1;\nmessage Fixture {}\n"
	noBaselineMessage  = "vks/relay: no compatible release to compare against"
)

func TestBreakingBaseline(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Fatal("buf is required for compatibility probes")
	}
	for _, scenario := range []string{
		"commit", "tag", "missing", "mutable", "initial-incompatible", "incompatible",
		"no-later-release", "later-release", "baseline-ref",
	} {
		t.Run(scenario, func(t *testing.T) {
			workspace, task := copyFileTask(t, filepath.Join("mise-tasks", "breaking"))
			initializeRepository(t, workspace)
			writeExecutable(t, filepath.Join(workspace, "buf.yaml"), "version: v2\nmodules:\n  - path: vks/relay/proto\nlint:\n  use: [MINIMAL]\nbreaking:\n  use: [FILE]\n")
			schema := filepath.Join(workspace, "vks/relay/proto/fixture/v1/fixture.proto")
			writeExecutable(t, schema, compatibleSchema)
			commitAll(t, workspace, "baseline")
			command := exec.Command("git", "-C", workspace, "rev-parse", "HEAD")
			sha, err := command.Output()
			if err != nil {
				t.Fatal(err)
			}
			baseline := strings.TrimSpace(string(sha))
			want := "strict compatibility verified"
			wantSuccess := true
			switch scenario {
			case "tag":
				runGit(t, workspace, "tag", "vks/relay/v1.9.0")
				writeSchema(t, schema, "syntax = \"proto3\";\npackage fixture.v1;\nmessage Fixture { bytes value = 1; }\n")
				commitAll(t, workspace, "new release")
				runGit(t, workspace, "tag", "vks/relay/v1.10.0")
				runGit(t, workspace, "tag", "v99.0.0", baseline)
				baseline = ""
				want = "strict compatibility verified against vks/relay/v1.10.0"
			case "missing":
				baseline = strings.Repeat("0", 40)
				want = "requested compatibility baseline is unavailable"
				wantSuccess = false
			case "mutable":
				baseline = "HEAD"
				want = "BASELINE_REF must be a full commit SHA"
				wantSuccess = false
			case "incompatible":
				writeSchema(t, schema, incompatibleSchema)
				want = "value"
				wantSuccess = false
			case "initial-incompatible":
				writeSchema(t, schema, incompatibleSchema)
				commitAll(t, workspace, "incompatible change")
				baseline = ""
				want = noBaselineMessage
			case "no-later-release":
				runGit(t, workspace, "tag", "vks/relay/v0.0.9")
				runGit(t, workspace, "tag", "vks/relay/v0.1.0")
				writeSchema(t, schema, incompatibleSchema)
				commitAll(t, workspace, "incompatible change")
				baseline = ""
				want = noBaselineMessage
			case "later-release":
				runGit(t, workspace, "tag", "vks/relay/v0.1.0")
				runGit(t, workspace, "tag", "vks/relay/v0.1.1")
				writeSchema(t, schema, incompatibleSchema)
				commitAll(t, workspace, "incompatible change")
				baseline = ""
				want = "value"
				wantSuccess = false
			case "baseline-ref":
				runGit(t, workspace, "tag", "vks/relay/v0.1.0")
				writeSchema(t, schema, incompatibleSchema)
				commitAll(t, workspace, "incompatible change")
				runGit(t, workspace, "tag", "vks/relay/v0.2.0")
				want = "value"
				wantSuccess = false
			}
			output, err := runFileTask(task, workspace, []string{"BASELINE_REF=" + baseline})
			if (err == nil) != wantSuccess {
				t.Fatalf("unexpected result: %v\n%s", err, output)
			}
			if !strings.Contains(output, want) {
				t.Fatalf("missing diagnostic %q:\n%s", want, output)
			}
		})
	}
}

func TestReleaseCheckBaseline(t *testing.T) {
	for _, scenario := range []struct {
		name string
		tags []string
		want string
	}{
		{name: "no-release", want: noBaselineMessage},
		{name: "no-later-release", tags: []string{"vks/relay/v0.0.9", "vks/relay/v0.1.0"}, want: noBaselineMessage},
		{name: "later-release", tags: []string{"vks/relay/v0.1.0", "vks/relay/v0.9.0", "vks/relay/v0.10.0"}, want: "vks/relay: compatibility baseline vks/relay/v0.10.0"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			workspace, task := copyFileTask(t, filepath.Join("mise-tasks", "release", "check"))
			initializeRepository(t, workspace)
			commitAll(t, workspace, "baseline")
			for _, tag := range scenario.tags {
				runGit(t, workspace, "tag", tag)
			}
			output, err := runFileTask(task, workspace, nil)
			if err != nil {
				t.Fatalf("release check failed: %v\n%s", err, output)
			}
			if strings.TrimSpace(output) != scenario.want {
				t.Fatalf("release check printed %q, want %q", strings.TrimSpace(output), scenario.want)
			}
		})
	}
}

func commitAll(t *testing.T, workspace, message string) {
	t.Helper()

	runGit(t, workspace, "add", ".")
	runGit(t, workspace, "-c", "user.name=Contract Test", "-c", "user.email=contract-test@example.invalid", "commit", "-qm", message)
}

func writeSchema(t *testing.T, path, contents string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A shallow clone may lack the release tags, so the gate cannot tell "no later release"
// from "no tags fetched" there and refuses to stand down.
func TestBreakingRefusesToStandDownInAShallowClone(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Fatal("buf is required for compatibility probes")
	}
	origin := t.TempDir()
	initializeRepository(t, origin)
	writeExecutable(t, filepath.Join(origin, "buf.yaml"), "version: v2\nmodules:\n  - path: vks/relay/proto\nlint:\n  use: [MINIMAL]\nbreaking:\n  use: [FILE]\n")
	schema := filepath.Join(origin, "vks/relay/proto/fixture/v1/fixture.proto")
	writeExecutable(t, schema, compatibleSchema)
	commitAll(t, origin, "baseline")
	writeSchema(t, schema, incompatibleSchema)
	commitAll(t, origin, "incompatible change")

	workspace := filepath.Join(t.TempDir(), "clone")
	clone := exec.Command("git", "clone", "-q", "--depth", "1", "file://"+origin, workspace)
	if output, err := clone.CombinedOutput(); err != nil {
		t.Fatalf("shallow clone: %v\n%s", err, output)
	}
	_, task := copyFileTask(t, filepath.Join("mise-tasks", "breaking"))
	contents, err := os.ReadFile(task)
	if err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(workspace, "mise-tasks", "breaking"), string(contents))

	output, err := runFileTask(filepath.Join(workspace, "mise-tasks", "breaking"), workspace, nil)
	if err == nil {
		t.Fatalf("breaking stood down in a shallow clone:\n%s", output)
	}
	if !strings.Contains(output, "fetch full history and tags to select the compatibility baseline") {
		t.Fatalf("missing diagnostic:\n%s", output)
	}
}

func TestReleaseQualifyNeedsAVersionAboveTheLastIncompatibleRelease(t *testing.T) {
	fakeBin := filepath.Join(t.TempDir(), "bin")
	writeExecutable(t, filepath.Join(fakeBin, "mise"), "#!/bin/sh\necho checks passed\n")
	for _, scenario := range []struct {
		version string
		valid   bool
	}{
		{"v0.0.9", false},
		{"v0.1.0", false},
		{"v0.1.1", true},
		{"v1.0.0", true},
	} {
		t.Run(scenario.version, func(t *testing.T) {
			workspace, task := copyFileTask(t, filepath.Join("mise-tasks", "release", "qualify"))
			initializeRepository(t, workspace)
			commitAll(t, workspace, "candidate")
			output, err := runFileTask(task, workspace, []string{
				"VERSION=" + scenario.version,
				"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
			})
			if (err == nil) != scenario.valid {
				t.Fatalf("unexpected result: %v\n%s", err, output)
			}
			if !scenario.valid && !strings.Contains(output, "VERSION must be above vks/relay/v0.1.0") {
				t.Fatalf("missing diagnostic:\n%s", output)
			}
		})
	}
}
