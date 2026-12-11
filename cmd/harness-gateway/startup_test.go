package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harness-gateway/harness-gateway/internal/buildinfo"
)

func TestHealthServesBeforeVersionProbeCompletes(t *testing.T) {
	reserve, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reserve.Addr().String()
	if err := reserve.Close(); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	release := filepath.Join(dir, "release")
	logfile, err := os.Create(filepath.Join(dir, "gateway.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer logfile.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	gateway := exec.CommandContext(ctx, executable, "--listen", address, "--harnesses", "codex",
		"--codex-path", executable, "--directory", dir, "--log-format", "json")
	gateway.Env = append(os.Environ(), "HARNESS_GATEWAY_STARTUP_TEST=1",
		"HARNESS_GATEWAY_VERSION_TEST=delayed", "HARNESS_GATEWAY_VERSION_RELEASE="+release, "GORACE=atexit_sleep_ms=0")
	gateway.Stderr = logfile
	launch := time.Now()
	if err := gateway.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = gateway.Wait()
	}()
	client := &http.Client{Transport: &http.Transport{}, Timeout: time.Second}
	defer client.CloseIdleConnections()
	for {
		response, err := client.Get("http://" + address + "/health")
		if err == nil {
			var health struct{ Status string }
			err = json.NewDecoder(response.Body).Decode(&health)
			response.Body.Close()
			if err != nil || response.StatusCode != 200 || health.Status != "ok" {
				t.Fatalf("unhealthy gateway: status=%d body=%+v err=%v", response.StatusCode, health, err)
			}
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("gateway health unavailable: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Logf("launch to /health with a held version probe: %s", time.Since(launch))
	if err := os.WriteFile(release, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for {
		data, err := os.ReadFile(logfile.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if snapshot, err := decodeStartupSnapshot(line); err == nil {
				if snapshot.Build != buildinfo.Revision() || len(snapshot.HarnessDetails) != 1 ||
					snapshot.HarnessDetails[0].Version != "1.2.3" {
					t.Fatalf("incomplete startup identity after version probe: %+v", snapshot)
				}
				return
			}
		}
		if ctx.Err() != nil {
			t.Fatalf("no startup record: %s", data)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
