package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestAutoHarnessSelection(t *testing.T) {
	for _, names := range [][]string{nil, {"codex"}, {"copilot"}, {"codex", "copilot"}} {
		t.Run(strings.Join(names, ","), func(t *testing.T) {
			bin := t.TempDir()
			for _, name := range names {
				file := name
				if runtime.GOOS == "windows" {
					file += ".exe"
				}
				if err := os.WriteFile(filepath.Join(bin, file), nil, 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin)
			options, err := parseOptions([]string{"--harnesses", "auto"}, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			_, backends, harnesses, err := prepareGateway(options)
			if len(names) == 0 {
				if err == nil || !strings.Contains(err.Error(), "install one on PATH") {
					t.Fatalf("want actionable missing CLI error, got %v", err)
				}
				return
			}
			if err != nil || len(backends) != len(names) || len(harnesses) != len(names) {
				t.Fatalf("got %d backends, %d harnesses, error %v", len(backends), len(harnesses), err)
			}
			var selected []string
			for i, harness := range harnesses {
				selected = append(selected, harness.name)
				if backends[i].Model.ID != harness.name || filepath.Dir(harness.executable) != bin {
					t.Fatalf("unexpected selection: %+v", harness)
				}
			}
			if !slices.Equal(selected, names) || len(skippedHarnesses("auto", harnesses)) != 2-len(names) {
				t.Fatalf("unexpected selection: %v", selected)
			}
			if len(names) == 1 {
				options.harnesses = "codex,copilot"
				if _, _, _, err := prepareGateway(options); err == nil {
					t.Fatal("explicit selection did not fail for missing provider")
				}
			}
		})
	}
}

func TestAutoHarnessRejectsExplicitMissingExecutable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	options, err := parseOptions([]string{"--harnesses", "auto", "--copilot-path", "copilot"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := prepareGateway(options); err == nil || !strings.Contains(err.Error(), "find copilot CLI") {
		t.Fatalf("explicit missing executable was not reported: %v", err)
	}
}

func TestServiceAutoPinsResolvedHarness(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("systemd user unit generation targets Linux")
	}
	bin := t.TempDir()
	path := filepath.Join(bin, "codex")
	if err := os.WriteFile(path, nil, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	var unit strings.Builder
	if err := serviceCommand(t.Context(), []string{"install", "--dry-run", "--harnesses", "auto"}, &unit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unit.String(), `"--harnesses" "codex" "--timeout"`) ||
		!strings.Contains(unit.String(), `"--codex-path" "`+path+`"`) ||
		strings.Contains(unit.String(), "--copilot-path") {
		t.Fatalf("unit should run the pinned Codex executable regardless of the runtime PATH:\n%s", &unit)
	}
}
