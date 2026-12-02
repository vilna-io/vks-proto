package relay_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseCheckFileTaskFailsClosedWhenGitFails(t *testing.T) {
	workspace, task := copyFileTask(t, filepath.Join("mise-tasks", "release", "check"))
	fakeBin := filepath.Join(t.TempDir(), "bin")
	writeExecutable(t, filepath.Join(fakeBin, "git"), "#!/bin/sh\nexit 73\n")

	output, err := runFileTask(task, workspace, []string{"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH")})
	if err == nil {
		t.Fatalf("release check accepted failed Git tag discovery:\n%s", output)
	}
	if !strings.Contains(output, "failed to list relay release tags") {
		t.Fatalf("release check reported the wrong Git failure:\n%s", output)
	}
}

func TestBreakingFileTaskFailsClosedWhenGitFails(t *testing.T) {
	workspace, task := copyFileTask(t, filepath.Join("mise-tasks", "breaking"))
	fakeBin := filepath.Join(t.TempDir(), "bin")
	writeExecutable(t, filepath.Join(fakeBin, "buf"), "#!/bin/sh\nexit 0\n")
	writeExecutable(t, filepath.Join(fakeBin, "git"), "#!/bin/sh\nexit 73\n")

	output, err := runFileTask(task, workspace, []string{"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH")})
	if err == nil {
		t.Fatalf("breaking check accepted failed Git tag discovery:\n%s", output)
	}
	if !strings.Contains(output, "failed to list relay compatibility tags") {
		t.Fatalf("breaking check reported the wrong Git failure:\n%s", output)
	}
}

func copyFileTask(t *testing.T, relativePath string) (string, string) {
	t.Helper()

	workspace := t.TempDir()
	source := filepath.Join(repositoryRoot(t), relativePath)
	destination := filepath.Join(workspace, relativePath)
	contents, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read file task %s: %v", source, err)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o750); err != nil {
		t.Fatalf("create file task directory: %v", err)
	}
	if err := os.WriteFile(destination, contents, 0o750); err != nil {
		t.Fatalf("copy file task: %v", err)
	}

	return workspace, destination
}

func initializeRepository(t *testing.T, workspace string) {
	t.Helper()

	runGit(t, workspace, "init", "-q", "-b", "main")
}

func runGit(t *testing.T, workspace string, arguments ...string) {
	t.Helper()

	commandArguments := append([]string{"-C", workspace}, arguments...)
	command := exec.Command("git", commandArguments...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
}

func runFileTask(task, workspace string, environment []string) (string, error) {
	command := exec.Command(task)
	command.Dir = workspace
	command.Env = append(append(os.Environ(), "BASELINE_REF="), environment...)
	output, err := command.CombinedOutput()

	return string(output), err
}

func writeExecutable(t *testing.T, path, contents string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create executable directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o750); err != nil {
		t.Fatalf("write executable %s: %v", path, err)
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}

	return root
}
