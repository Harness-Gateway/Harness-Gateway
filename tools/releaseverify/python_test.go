package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestPythonSDK(t *testing.T) {
	python := os.Getenv("HARNESS_GATEWAY_PYTHON_SDK")
	if python == "" {
		t.Skip("set HARNESS_GATEWAY_PYTHON_SDK to a Python executable with the pinned SDK installed")
	}
	if runtime.GOOS != "linux" {
		t.Skip("Python acceptance observes fixture retirement through Linux procfs")
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	root := t.TempDir()
	fixtures, err := buildFixtures(ctx, repo, root)
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "harness-gateway")
	if _, err := runCommand(ctx, repo, os.Environ(), "go", "build", "-o", binary, "./cmd/harness-gateway"); err != nil {
		t.Fatal(err)
	}
	err = withFixtureGateway(ctx, root, binary, "codex,copilot", fixtures, func(ctx context.Context, base string) error {
		script := filepath.Join(repo, "examples", "python-openai", "test_sdk.py")
		output, err := runCommand(ctx, root, os.Environ(), python, script, base+"/v1", filepath.Join(root, "copilot-pid"))
		t.Logf("%s", output)
		return err
	})
	if err != nil {
		log, readErr := os.ReadFile(filepath.Join(root, filepath.Base(root)+".log"))
		if readErr == nil {
			t.Logf("gateway log:\n%s", log)
		}
		t.Fatal(err)
	}
}
