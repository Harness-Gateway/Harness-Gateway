//go:build linux

package systemd_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Run only in an isolated user account with a real systemd user manager.
// The CI wrapper creates that account; no provider credentials are used.
func TestSystemdUserService(t *testing.T) {
	if os.Getenv("HARNESS_GATEWAY_TEST_SYSTEMD") != "1" {
		t.Skip("requires an isolated systemd user manager; see ci.sh")
	}
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprintf("explicit-directory=%t", explicit), func(t *testing.T) {
			testSystemdUserService(t, explicit)
		})
	}
}

func testSystemdUserService(t *testing.T, explicitDirectory bool) {
	runtimeRoot := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtimeRoot) {
		t.Fatal("test requires an absolute XDG_RUNTIME_DIR")
	}
	runtimeDirectory := filepath.Join(runtimeRoot, "harness-gateway")
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	unit := filepath.Join(config, "systemd", "user", "harness-gateway.service")
	for _, path := range []string{unit, unit + ".d"} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("test refuses an existing service/configuration: %s (%v)", path, err)
		}
	}
	directory := filepath.Join(t.TempDir(), `space %u $HOME "quote" \backslash Ω `)
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	paths := make(map[string]string)
	for _, name := range []string{"gateway", "codex", "copilot"} {
		source := os.Getenv("HARNESS_GATEWAY_SYSTEMD_" + strings.ToUpper(name))
		if source == "" {
			t.Fatalf("missing prebuilt %s executable", name)
		}
		contents, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		paths[name] = filepath.Join(directory, name)
		if err := os.WriteFile(paths[name], contents, 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Mimic npm launchers: their interpreter is found only through the PATH
	// captured by installation, not the systemd manager's original environment.
	runner := filepath.Join(directory, "harness-fixture-runner")
	launcher := `#!/bin/sh
target=$1
shift
if [ -f "${HG_DETACH_TRIGGER:-}" ]; then
  setsid /bin/sleep 120 </dev/null >/dev/null 2>&1 &
  detached=$!
  printf '%s' "$detached" > "$HG_DETACHED_PIDS/$detached"
fi
exec "$target-real" "$@"
`
	if err := os.WriteFile(runner, []byte(launcher), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"codex", "copilot"} {
		if err := os.Rename(paths[name], paths[name]+"-real"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(paths[name], []byte("#!/usr/bin/env harness-fixture-runner\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", directory+":"+os.Getenv("PATH"))
	command := func(name string, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = directory
		cmd.WaitDelay = 2 * time.Second
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	ctl := func(args ...string) string { return command("systemctl", append([]string{"--user"}, args...)...) }
	installArgs := []string{"service", "install", "--listen=127.0.0.1:0", "--harnesses=auto",
		"--codex-path=" + paths["codex"], "--copilot-path=" + paths["copilot"]}
	workspace := filepath.Join(runtimeDirectory, "work")
	if explicitDirectory {
		installArgs = append(installArgs, "--directory="+directory)
		workspace = directory
	}
	command(paths["gateway"], installArgs...)
	configured, err := os.ReadFile(unit)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(configured), `"--harnesses" "codex,copilot"`) {
		t.Fatalf("auto selection was not pinned in ExecStart:\n%s", configured)
	}
	if _, err := os.Stat(runtimeDirectory); !os.IsNotExist(err) {
		t.Fatalf("installation created runtime state before service start: %v", err)
	}
	t.Cleanup(func() {
		if _, err := os.Lstat(unit); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if output, err := exec.CommandContext(ctx, paths["gateway"], "service", "uninstall").CombinedOutput(); err != nil {
				t.Errorf("uninstall cleanup: %v\n%s", err, output)
			}
		}
		if err := os.RemoveAll(unit + ".d"); err != nil {
			t.Error(err)
		}
	})
	if ctl("show", "--property=ActiveState", "--value", "harness-gateway.service") != "inactive" {
		t.Fatal("install started the service")
	}
	pids := filepath.Join(directory, "pids")
	if err := os.Mkdir(pids, 0700); err != nil {
		t.Fatal(err)
	}
	detachedPids, detachTrigger := filepath.Join(directory, "detached-pids"), filepath.Join(directory, "detach-trigger")
	if err := os.Mkdir(detachedPids, 0700); err != nil {
		t.Fatal(err)
	}
	// These variables belong only to the test unit, never the generated user unit.
	dropin := "[Service]\nEnvironment=HARNESS_GATEWAY_CODEX_TEST=acceptance\nEnvironment=HARNESS_GATEWAY_COPILOT_TEST=acceptance\n"
	for key, value := range map[string]string{"HG_DETACH_TRIGGER": detachTrigger, "HG_DETACHED_PIDS": detachedPids, "HARNESS_GATEWAY_ACCEPTANCE_PIDS": pids, "HARNESS_GATEWAY_COPILOT_PID": filepath.Join(directory, "copilot-pid"), "HARNESS_GATEWAY_COPILOT_LOG": filepath.Join(directory, "copilot.log")} {
		// Paths contain '$' and '%': Environment values expand specifiers only.
		value = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`).Replace(key + "=" + value)
		dropin += "Environment=\"" + value + "\"\n"
	}
	if err := os.Mkdir(unit+".d", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unit+".d", "fixture.conf"), []byte(dropin), 0600); err != nil {
		t.Fatal(err)
	}
	ctl("daemon-reload")
	command(paths["gateway"], "service", "enable")
	if ctl("show", "--property=ActiveState", "--value", "harness-gateway.service") != "inactive" {
		t.Fatal("enable without --now started the service")
	}
	link := filepath.Join(filepath.Dir(unit), "default.target.wants", filepath.Base(unit))
	if target, err := filepath.EvalSymlinks(link); err != nil || target != unit {
		t.Fatalf("autostart target link: %s %v", target, err)
	}
	command(paths["gateway"], "service", "start")
	client := &http.Client{Timeout: 25 * time.Second}
	defer client.CloseIdleConnections()
	urlPattern := regexp.MustCompile(`"url":"(http://127\.0\.0\.1:[0-9]+)"`)
	ready := func() (string, string) {
		t.Helper()
		var base, pid string
		poll(t, 20*time.Second, func() bool {
			pid = ctl("show", "--property=MainPID", "--value", "harness-gateway.service")
			invocation := ctl("show", "--property=InvocationID", "--value", "harness-gateway.service")
			if pid == "0" || invocation == "" {
				return false
			}
			logs := command("journalctl", "--user", "--no-pager", "--output=cat", "_SYSTEMD_INVOCATION_ID="+invocation)
			match := urlPattern.FindStringSubmatch(logs)
			if len(match) == 0 {
				return false
			}
			base = match[1]
			response, err := client.Get(base + "/health")
			if err != nil {
				return false
			}
			defer response.Body.Close()
			return response.StatusCode == 200
		})
		cwd, err := os.Readlink(filepath.Join("/proc", pid, "cwd"))
		if err != nil || cwd != workspace {
			t.Fatalf("service working directory: got %q, want %q (%v)", cwd, workspace, err)
		}
		for _, path := range []string{runtimeDirectory, workspace} {
			info, err := os.Stat(path)
			if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
				t.Fatalf("workspace privacy: %s %v %v", path, info, err)
			}
		}
		return base, pid
	}
	base, pid := ready()
	for _, args := range [][]string{{"service", "status"}, {"status"}} {
		status := command(paths["gateway"], args...)
		for _, expected := range []string{"active (running)", base + "/docs", base + "/v1", "HARNESS", "0.0.0-fixture", workspace, "CLI default", paths["codex"], paths["copilot"], "harness-gateway logs --follow"} {
			if !strings.Contains(status, expected) {
				t.Fatalf("dashboard missing %q: %s", expected, status)
			}
		}
		if strings.Contains(status, "Press Ctrl+C") || strings.Contains(status, "not recorded") {
			t.Fatalf("service dashboard used foreground or legacy metadata: %s", status)
		}
	}
	if raw := command(paths["gateway"], "status", "--raw"); !strings.Contains(raw, "Loaded:") {
		t.Fatalf("raw status lost native systemd details: %s", raw)
	}
	if logs := command(paths["gateway"], "logs", "--lines=20"); !strings.Contains(logs, "INFO") || !strings.Contains(logs, "Harness-Gateway listening") || strings.Contains(logs, `"msg":`) {
		t.Fatalf("journal is not readable: %s", logs)
	}
	if raw := command(paths["gateway"], "service", "logs", "--raw", "-n", "20"); !strings.Contains(raw, `"msg":"Harness-Gateway listening"`) {
		t.Fatalf("raw logs lost the original JSON: %s", raw)
	}
	testLogFollower(t, paths["gateway"])
	if ctl("show", "--property=MainPID", "--value", "harness-gateway.service") != pid {
		t.Fatal("closing the log viewer interrupted the service")
	}
	command(paths["gateway"], "service", "disable")
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("disable left the autostart link")
	}
	if ctl("show", "--property=MainPID", "--value", "harness-gateway.service") != pid {
		t.Fatal("disable without --now interrupted the running service")
	}
	command(paths["gateway"], "service", "enable", "--now")
	catalog, err := client.Get(base + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	models, readErr := io.ReadAll(catalog.Body)
	_ = catalog.Body.Close()
	if readErr != nil || catalog.StatusCode != 200 || !strings.Contains(string(models), "codex/native-one") || !strings.Contains(string(models), "copilot/native-one") {
		t.Fatalf("service discovery: %v HTTP %d %s", readErr, catalog.StatusCode, models)
	}
	smoke := func(base string) {
		for _, model := range []string{"codex", "copilot"} {
			for _, stream := range []bool{false, true} {
				request, err := http.NewRequestWithContext(t.Context(), "POST", base+"/v1/chat/completions", strings.NewReader(chatBody(model, "normal", stream)))
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("Content-Type", "application/json")
				response, err := client.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				data, readErr := io.ReadAll(response.Body)
				_ = response.Body.Close()
				if readErr != nil || response.StatusCode != 200 {
					t.Fatalf("%s stream=%t: %v HTTP %d %s", model, stream, readErr, response.StatusCode, data)
				}
				if stream && !strings.Contains(string(data), "data: [DONE]") {
					t.Fatalf("incomplete SSE: %s", data)
				}
				if !stream && !strings.Contains(string(data), "hello world") {
					t.Fatalf("missing buffered text: %s", data)
				}
			}
		}
	}
	smoke(base)
	if !explicitDirectory {
		dropInPath := filepath.Join(unit+".d", "fixture.conf")
		checkBuild := func(binary string) {
			base, pid = ready()
			versionOutput := command(binary, "--version")
			_, build, ok := strings.Cut(versionOutput, " (")
			build, _, foundPlatform := strings.Cut(build, "; ")
			if !ok || !foundPlatform {
				t.Fatalf("unexpected version output: %s", versionOutput)
			}
			status := command(paths["gateway"], "status")
			if !strings.Contains(status, build) {
				t.Fatalf("unexpected running build: want %q in %s", build, status)
			}
			if retained, err := os.ReadFile(dropInPath); err != nil || string(retained) != dropin {
				t.Fatalf("upgrade changed the service drop-in: %v", err)
			}
			smoke(base)
		}
		replace := func(from, to string) {
			data, err := os.ReadFile(from)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(to+".new", data, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(to+".new", to); err != nil {
				t.Fatal(err)
			}
		}
		candidate := os.Getenv("HARNESS_GATEWAY_SYSTEMD_GATEWAY")
		previous := os.Getenv("HARNESS_GATEWAY_SYSTEMD_PREVIOUS")
		for _, pair := range [][2]string{
			{previous, os.Getenv("HARNESS_GATEWAY_SYSTEMD_PREVIOUS_COPILOT")},
			{candidate, os.Getenv("HARNESS_GATEWAY_SYSTEMD_COPILOT")},
			{previous, os.Getenv("HARNESS_GATEWAY_SYSTEMD_PREVIOUS_COPILOT")},
			{candidate, os.Getenv("HARNESS_GATEWAY_SYSTEMD_COPILOT")},
		} {
			// These intentionally rapid fixture restarts must not consume
			// the service's start-limit budget for the lifecycle tests below.
			ctl("reset-failed", "harness-gateway.service")
			replace(pair[1], paths["copilot"]+"-real")
			replace(pair[0], paths["gateway"])
			command(paths["gateway"], "service", "restart")
			checkBuild(pair[0])
		}
	}
	for _, action := range []string{"restart", "crash", "stop"} {
		t.Run(action, func(t *testing.T) {
			marker := filepath.Join(workspace, "workspace-state")
			for _, path := range []string{marker, filepath.Join(runtimeDirectory, "temporary-state")} {
				if err := os.WriteFile(path, []byte("previous invocation"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			type held struct {
				body   io.ReadCloser
				reader *bufio.Reader
			}
			if err := os.WriteFile(detachTrigger, []byte("detach"), 0600); err != nil {
				t.Fatal(err)
			}
			var streams []held
			for _, model := range []string{"codex", "copilot"} {
				request, err := http.NewRequestWithContext(t.Context(), "POST", base+"/v1/chat/completions", strings.NewReader(chatBody(model, "hold", true)))
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("Content-Type", "application/json")
				response, err := client.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = response.Body.Close() })
				if response.StatusCode != 200 {
					t.Fatalf("hold request: HTTP %d", response.StatusCode)
				}
				reader := bufio.NewReader(response.Body)
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(line, `"content":"ready"`) {
						break
					}
				}
				streams = append(streams, held{response.Body, reader})
			}
			if err := os.Remove(detachTrigger); err != nil {
				t.Fatal(err)
			}
			// The launcher starts a new session. It escapes the CLI process
			// group but must remain in the service's cgroup for final cleanup.
			entries, err := os.ReadDir(detachedPids)
			if err != nil || len(entries) != 2 {
				t.Fatalf("detached fixtures: entries=%v error=%v", entries, err)
			}
			serviceGroup, err := os.ReadFile("/proc/" + pid + "/cgroup")
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				detached, err := strconv.Atoi(entry.Name())
				if err != nil {
					t.Fatal(err)
				}
				poll(t, time.Second, func() bool {
					group, groupErr := syscall.Getpgid(detached)
					session, sessionErr := unix.Getsid(detached)
					return groupErr == nil && sessionErr == nil && group == detached && session == detached
				})
				group, err := os.ReadFile("/proc/" + entry.Name() + "/cgroup")
				if err != nil || string(group) != string(serviceGroup) {
					t.Fatalf("detached PID %d left service cgroup: %s %v", detached, group, err)
				}
			}
			if action == "crash" {
				ctl("kill", "--signal=SIGKILL", "--kill-whom=main", "harness-gateway.service")
			} else {
				command(paths["gateway"], "service", action)
			}
			for _, stream := range streams {
				data, err := io.ReadAll(stream.reader)
				_ = stream.body.Close()
				if action != "crash" && (err != nil || !strings.Contains(string(data), "gateway_shutting_down") || strings.Contains(string(data), "[DONE]")) {
					t.Fatalf("graceful service stop lost interruption: %v %s", err, data)
				}
			}
			poll(t, 20*time.Second, func() bool { return allExited(t, pids) && allExited(t, detachedPids) })
			for _, entry := range entries {
				if err := os.Remove(filepath.Join(detachedPids, entry.Name())); err != nil {
					t.Fatal(err)
				}
			}
			if action == "stop" {
				time.Sleep(5500 * time.Millisecond)
				if ctl("show", "--property=ActiveState", "--value", "harness-gateway.service") != "inactive" {
					t.Fatal("explicit stop was automatically restarted")
				}
				if _, err := os.Stat(runtimeDirectory); !os.IsNotExist(err) {
					t.Fatal("service temporary directory remains after stop")
				}
			} else {
				previous := pid
				poll(t, 25*time.Second, func() bool {
					value := ctl("show", "--property=MainPID", "--value", "harness-gateway.service")
					return value != "0" && value != previous
				})
				base, pid = ready()
				if status := command(paths["gateway"], "status"); !strings.Contains(status, base+"/docs") {
					t.Fatalf("status read a previous invocation's listener after %s: %s", action, status)
				}
				entries, err := os.ReadDir(runtimeDirectory)
				if err != nil {
					t.Fatal(err)
				}
				if explicitDirectory && len(entries) != 0 || !explicitDirectory && (len(entries) != 1 || entries[0].Name() != "work") {
					t.Fatalf("previous invocation left temporary state: %v", entries)
				}
			}
			_, err = os.Stat(marker)
			if explicitDirectory && err != nil || !explicitDirectory && !os.IsNotExist(err) {
				t.Fatalf("workspace persistence: explicit=%t, marker error=%v", explicitDirectory, err)
			}
		})
	}
	// Status must remain useful when inactive, while retaining a failure status.
	status := exec.CommandContext(t.Context(), paths["gateway"], "service", "status")
	if output, err := status.CombinedOutput(); err == nil || !strings.Contains(string(output), "inactive (dead)") {
		t.Fatalf("inactive service status: %v\n%s", err, output)
	}
	command(paths["gateway"], "service", "enable", "--now")
	ready()
	command(paths["gateway"], "service", "disable", "--now")
	if ctl("show", "--property=ActiveState", "--value", "harness-gateway.service") != "inactive" {
		t.Fatal("disable --now did not stop the service")
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("disable --now left the autostart link")
	}
	// Leave an autostart link to exercise uninstall's existing disable behavior.
	command(paths["gateway"], "service", "enable")
	command(paths["gateway"], "service", "uninstall")
	if _, err := os.Lstat(unit); !os.IsNotExist(err) {
		t.Fatal("uninstall left unit file")
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("uninstall left autostart link")
	}
	if _, err := os.Stat(filepath.Join(unit+".d", "fixture.conf")); err != nil {
		t.Fatal("uninstall removed custom drop-ins")
	}
}

type logReadiness struct {
	once  sync.Once
	ready chan struct{}
}

func (writer *logReadiness) Write(data []byte) (int, error) {
	writer.once.Do(func() { close(writer.ready) })
	return len(data), nil
}

func testLogFollower(t *testing.T, gateway string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ready := &logReadiness{ready: make(chan struct{})}
	command := exec.CommandContext(ctx, gateway, "logs", "--follow", "--lines=20")
	command.WaitDelay = 2 * time.Second
	command.Stdout = ready
	var diagnostics strings.Builder
	command.Stderr = &diagnostics
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	select {
	case <-ready.ready:
	case err := <-done:
		t.Fatalf("log follower exited before output: %v %s", err, &diagnostics)
	case <-ctx.Done():
		<-done
		t.Fatal("log follower did not produce output")
	}
	if err := command.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Ctrl+C did not close the viewer cleanly: %v %s", err, &diagnostics)
	}
}

func chatBody(model, text string, stream bool) string {
	return fmt.Sprintf(`{"model":%q,"messages":[{"role":"system","content":"Be brief"},{"role":"user","content":%q}],"stream":%t}`, model, text, stream)
}

func poll(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for service/process state")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func allExited(t *testing.T, directory string) bool {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Kill(pid, 0); err == nil {
			return false
		} else if err != syscall.ESRCH {
			t.Fatalf("probe child PID %d: %v", pid, err)
		}
	}
	return true
}
