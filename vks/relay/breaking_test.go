package relay_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBreakingBaseline(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Fatal("buf is required for compatibility probes")
	}
	for _, scenario := range []string{"commit", "tag", "missing", "mutable", "initial-incompatible", "incompatible"} {
		t.Run(scenario, func(t *testing.T) {
			workspace, task := copyFileTask(t, filepath.Join("mise-tasks", "breaking"))
			initializeRepository(t, workspace)
			writeExecutable(t, filepath.Join(workspace, "buf.yaml"), "version: v2\nmodules:\n  - path: vks/relay/proto\nlint:\n  use: [MINIMAL]\nbreaking:\n  use: [FILE]\n")
			schema := filepath.Join(workspace, "vks/relay/proto/fixture/v1/fixture.proto")
			writeExecutable(t, schema, "syntax = \"proto3\";\npackage fixture.v1;\nmessage Fixture { string value = 1; }\n")
			runGit(t, workspace, "add", ".")
			runGit(t, workspace, "-c", "user.name=Contract Test", "-c", "user.email=contract-test@example.invalid", "commit", "-qm", "baseline")
			command := exec.Command("git", "-C", workspace, "rev-parse", "HEAD")
			sha, err := command.Output()
			if err != nil {
				t.Fatal(err)
			}
			baseline := strings.TrimSpace(string(sha))
			want := "strict compatibility verified"
			switch scenario {
			case "tag":
				runGit(t, workspace, "tag", "vks/relay/v1.9.0")
				if err := os.WriteFile(schema, []byte("syntax = \"proto3\";\npackage fixture.v1;\nmessage Fixture { bytes value = 1; }\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				runGit(t, workspace, "add", ".")
				runGit(t, workspace, "-c", "user.name=Contract Test", "-c", "user.email=contract-test@example.invalid", "commit", "-qm", "new release")
				runGit(t, workspace, "tag", "vks/relay/v1.10.0")
				runGit(t, workspace, "tag", "v99.0.0", strings.TrimSpace(string(sha)))
				baseline = ""
			case "missing":
				baseline = strings.Repeat("0", 40)
				want = "requested compatibility baseline is unavailable"
			case "mutable":
				baseline = "HEAD"
				want = "BASELINE_REF must be a full commit SHA"
			case "initial-incompatible", "incompatible":
				if scenario == "initial-incompatible" {
					baseline = ""
				}
				if err := os.WriteFile(schema, []byte("syntax = \"proto3\";\npackage fixture.v1;\nmessage Fixture {}\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if scenario == "initial-incompatible" {
					runGit(t, workspace, "add", ".")
					runGit(t, workspace, "-c", "user.name=Contract Test", "-c", "user.email=contract-test@example.invalid", "commit", "-qm", "incompatible change")
				}
				want = "value"
			}
			output, err := runFileTask(task, workspace, []string{"BASELINE_REF=" + baseline})
			if (err == nil) != (scenario == "commit" || scenario == "tag") {
				t.Fatalf("unexpected result: %v\n%s", err, output)
			}
			if !strings.Contains(output, want) {
				t.Fatalf("missing diagnostic %q:\n%s", want, output)
			}
		})
	}
}
