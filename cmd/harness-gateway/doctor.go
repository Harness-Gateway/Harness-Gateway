package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/harness-gateway/harness-gateway/internal/adapters/inbound/openai"
	"github.com/harness-gateway/harness-gateway/internal/adapters/outbound/codex"
	"github.com/harness-gateway/harness-gateway/internal/adapters/outbound/copilot"
	"github.com/harness-gateway/harness-gateway/internal/buildinfo"
	"github.com/spf13/pflag"
)

type doctorCheck struct {
	name, detail, action string
	err                  error
	info                 bool
}

func doctorCommand(parent context.Context, args []string, output io.Writer) error {
	var options options
	options.concurrency, options.logFormat = 2, "text"
	flags := pflag.NewFlagSet("harness-gateway doctor", pflag.ContinueOnError)
	flags.SetOutput(output)
	flags.BoolVarP(&options.help, "help", "h", false, "show this help")
	flags.BoolVarP(&options.version, "version", "v", false, "print version and build identity")
	flags.StringVarP(&options.address, "listen", "l", "127.0.0.1:8789", "running gateway's loopback listen address")
	flags.StringVarP(&options.harnesses, "harnesses", "H", "codex,copilot", "comma-separated enabled harnesses, or auto")
	flags.StringVarP(&options.directory, "directory", "d", ".", "CLI working directory")
	flags.StringVar(&options.codexPath, "codex-path", "codex", "Codex CLI executable")
	flags.StringVar(&options.copilotPath, "copilot-path", "copilot", "Copilot CLI executable")
	flags.DurationVarP(&options.timeout, "timeout", "t", 30*time.Second, "total diagnostic deadline (including an optional inference probe)")
	var service, protocol, local bool
	var format string
	flags.BoolVar(&local, "local", false, "check CLI executables, versions, and protocols without contacting a gateway")
	flags.StringVar(&format, "format", "text", "report format: text or json")
	flags.BoolVar(&protocol, "protocol", false, "also check each CLI protocol handshake without inference")
	var probe string
	flags.BoolVar(&service, "service", false, "inspect the managed Linux service's current invocation instead of foreground settings")
	flags.StringVar(&probe, "probe", "", "also run one inference request using this model ID (uses account allowance)")
	flags.Usage = func() {
		fmt.Fprintln(output, "Usage: harness-gateway doctor [options]\n\nCheck configuration, CLI versions, gateway liveness and model discovery.\nOnly --probe MODEL runs inference. --local checks CLI protocols without a listener.\n--service reads current service settings.\n\nOptions:")
		flags.PrintDefaults()
	}
	if err := parseGatewayFlags(flags, &options, args); err != nil {
		return err
	}
	if format != "text" && format != "json" {
		return errors.New("format must be text or json")
	}
	if local {
		for _, name := range []string{"listen", "service", "probe"} {
			if flags.Changed(name) {
				return fmt.Errorf("--local cannot be combined with --%s", name)
			}
		}
		protocol = true
	}
	if options.version {
		if format == "json" {
			return printDoctorJSON(output, []doctorCheck{{name: "installed gateway", detail: buildinfo.String()}})
		}
		_, err := fmt.Fprintln(output, buildinfo.String())
		return err
	}
	if options.timeout <= 0 {
		return errors.New("timeout must be positive")
	}
	if flags.Changed("probe") && strings.TrimSpace(probe) == "" {
		return errors.New("probe requires a nonempty model ID")
	}
	if service {
		for _, name := range []string{"listen", "harnesses", "directory", "codex-path", "copilot-path"} {
			if flags.Changed(name) {
				return fmt.Errorf("--service reads running settings; --%s cannot override them", name)
			}
		}
	}
	printChecks := printDoctorChecks
	if format == "json" {
		printChecks = printDoctorJSON
	}
	ctx, cancel := context.WithTimeout(parent, options.timeout)
	defer cancel()
	executable, executableErr := os.Executable()
	checks := []doctorCheck{{name: "installed gateway", detail: buildinfo.String() + "; " + executable, err: executableErr}}
	baseURL := "http://" + options.address
	var directory string
	var harnesses []harnessStatus
	if service {
		serviceChecks, snapshot, err := doctorService(ctx)
		checks = append(checks, serviceChecks...)
		if err != nil {
			return printChecks(output, checks)
		}
		baseURL = snapshot.URL
		directory = snapshot.Directory
		for _, harness := range snapshot.HarnessDetails {
			harnesses = append(harnesses, harnessStatus{name: harness.Name, executable: harness.Executable, model: harness.Model})
		}
	} else {
		resolved, _, configured, err := prepareGateway(options)
		directory = resolved
		checks = append(checks, doctorCheck{name: "configuration", detail: directory, err: err, action: "Check --directory, --harnesses, and the CLI paths."})
		harnesses = configured
		if err == nil {
			for _, name := range skippedHarnesses(options.harnesses, harnesses) {
				checks = append(checks, doctorCheck{name: name + " CLI", detail: "skipped by auto selection; executable not found", info: true})
			}
		}
		if err != nil && strings.TrimSpace(options.harnesses) != "auto" {
			// Startup remains fail-fast. Diagnostics can still resolve and query
			// independent enabled CLIs after one executable lookup fails.
			seen := map[string]bool{}
			for _, name := range strings.Split(options.harnesses, ",") {
				name = strings.TrimSpace(name)
				if seen[name] {
					continue
				}
				seen[name] = true
				individual := options
				individual.harnesses = name
				_, _, resolved, resolveErr := prepareGateway(individual)
				if resolveErr != nil {
					checks = append(checks, doctorCheck{name: name + " CLI", err: resolveErr, action: "Install the CLI and add it to PATH, or supply its executable path."})
					continue
				}
				harnesses = append(harnesses, resolved...)
			}
		}
	}
	for _, harness := range harnesses {
		probeCtx, stop := context.WithTimeout(ctx, 20*time.Second)
		version, err := queryHarnessVersionInDirectory(probeCtx, harness.name, harness.executable, directory)
		stop()
		checks = append(checks, doctorCheck{name: harness.name + " CLI", detail: version + "; " + harness.executable, err: err, action: "Run the executable with --version and check its installation."})
		if protocol && err == nil {
			ctx, stop := context.WithTimeout(ctx, 10*time.Second)
			var handshakeErr error
			switch harness.name {
			case "codex":
				handshakeErr = (&codex.Harness{Path: harness.executable, Directory: directory}).CheckProtocol(ctx)
			case "copilot":
				handshakeErr = (&copilot.Harness{Path: harness.executable, Directory: directory}).CheckProtocol(ctx)
			}
			stop()
			checks = append(checks, doctorCheck{name: harness.name + " protocol", detail: "handshake completed", err: handshakeErr, action: "Use a gateway-compatible CLI version from the quickstart."})
		}
		if service {
			path, err := exec.LookPath(harness.name)
			if err != nil || !sameExecutable(path, harness.executable) {
				// A pinned service path may intentionally differ from the shell.
				checks = append(checks, doctorCheck{name: harness.name + " PATH", detail: "shell lookup differs; service uses " + harness.executable, info: true})
			}
		}
	}
	if !local {
		checks = append(checks, doctorHTTPChecks(ctx, baseURL, probe)...)
	}
	return printChecks(output, checks)
}

func doctorService(ctx context.Context) ([]doctorCheck, startupSnapshot, error) {
	var checks []doctorCheck
	if err := requireManagedService(); err != nil {
		return []doctorCheck{{name: "service", err: err}}, startupSnapshot{}, err
	}
	inspection, err := inspectService(ctx)
	if err != nil {
		return []doctorCheck{{name: "service", err: err}}, startupSnapshot{}, err
	}
	path, err := userServicePath()
	if err == nil {
		err = validateLoadedManagedService(path, inspection.properties)
	}
	if err != nil {
		return []doctorCheck{{name: "service", err: err}}, startupSnapshot{}, err
	}
	state := inspection.properties["ActiveState"] + "/" + inspection.properties["SubState"]
	if state != "active/running" {
		err = fmt.Errorf("service is %s; historical startup settings will not be probed", state)
	}
	checks = append(checks, doctorCheck{name: "service", detail: state + "; autostart " + inspection.properties["UnitFileState"], err: err})
	if err != nil {
		return checks, startupSnapshot{}, err
	}
	snapshot := inspection.snapshot
	err = inspection.snapshotErr
	if err == nil && (inspection.properties["InvocationID"] == "" || len(snapshot.HarnessDetails) == 0) {
		err = errors.New("current invocation lacks recorded harness settings; restart an updated gateway")
	}
	checks = append(checks, doctorCheck{name: "running gateway", detail: "v" + snapshot.Version + "; " + snapshot.Build + "; " + snapshot.URL, err: err})
	if err != nil {
		return checks, startupSnapshot{}, err
	}
	if snapshot.Version != buildinfo.Version {
		err = fmt.Errorf("installed v%s differs from running v%s; review the service executable and restart after upgrading", buildinfo.Version, snapshot.Version)
	}
	checks = append(checks, doctorCheck{name: "gateway version", detail: "installed and running release versions match (build identities shown above)", err: err})
	for _, harness := range snapshot.HarnessDetails {
		if (harness.Name != "codex" && harness.Name != "copilot") || !filepath.IsAbs(harness.Executable) {
			err = errors.New("current invocation has incomplete harness executable settings")
			checks = append(checks, doctorCheck{name: "service configuration", err: err})
			return checks, startupSnapshot{}, err
		}
	}
	info, directoryErr := os.Stat(snapshot.Directory)
	if directoryErr == nil && !info.IsDir() {
		directoryErr = errors.New("working directory is not a directory")
	}
	checks = append(checks, doctorCheck{name: "service directory", detail: snapshot.Directory, err: directoryErr})
	return checks, snapshot, nil
}

func sameExecutable(a, b string) bool {
	left, leftErr := os.Stat(a)
	right, rightErr := os.Stat(b)
	return leftErr == nil && rightErr == nil && os.SameFile(left, right)
}

// Never send diagnostic requests through environment proxies or redirects.
// Startup journal data and CLI flags must still pass the loopback boundary.
func doctorHTTPChecks(ctx context.Context, baseURL, probe string) []doctorCheck {
	u, err := url.Parse(baseURL)
	if err == nil && (u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/")) {
		err = errors.New("diagnostics require a plain loopback HTTP URL")
	}
	if err == nil {
		u.Host, err = numericLoopbackAddress(u.Host)
	}
	if err != nil {
		return []doctorCheck{{name: "gateway URL", err: err}}
	}
	baseURL = strings.TrimRight(u.String(), "/")
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var health openai.Health
	err = doctorRequest(ctx, client, http.MethodGet, baseURL+"/health", nil, &health)
	if err == nil && health.Status != "ok" {
		err = errors.New("health response did not report ok")
	}
	checks := []doctorCheck{{name: "gateway health", detail: baseURL + "/health (liveness only)", err: err, action: "Start the gateway and check its listen address."}}
	if err != nil && ctx.Err() != nil {
		return checks
	}
	var models openai.ModelList
	var modelHeaders http.Header
	err = doctorRequest(ctx, client, http.MethodGet, baseURL+"/v1/models", nil, &models, &modelHeaders)
	if degraded := modelHeaders.Get(openai.DegradedProvidersHeader); err == nil && degraded != "" {
		err = fmt.Errorf("catalog unavailable for %s; check gateway logs", degraded)
	}
	if err == nil && (models.Object != "list" || len(models.Data) == 0) {
		err = errors.New("model discovery returned no usable catalog")
	}
	if err == nil {
		for _, model := range models.Data {
			if strings.TrimSpace(model.Id) == "" {
				err = errors.New("model discovery returned an empty model ID")
				break
			}
		}
	}
	checks = append(checks, doctorCheck{name: "model discovery", detail: fmt.Sprintf("%d models/aliases; discovery does not prove inference access", len(models.Data)), err: err, action: "Check gateway logs and verify the selected CLI login and protocol."})
	if probe != "" {
		body, err := json.Marshal(map[string]any{"model": probe, "messages": []map[string]string{{"role": "user", "content": "Reply with OK."}}})
		var completion openai.Completion
		if err == nil {
			err = doctorRequest(ctx, client, http.MethodPost, baseURL+"/v1/chat/completions", body, &completion)
		}
		if err == nil && (completion.Object != "chat.completion" || len(completion.Choices) == 0 || completion.Choices[0].Message.Role != "assistant" || completion.Choices[0].Message.Content == nil || *completion.Choices[0].Message.Content == "") {
			err = errors.New("inference returned no assistant text")
		}
		checks = append(checks, doctorCheck{name: "inference probe", detail: probe, err: err, action: "Check the selected model and the CLI account permissions."})
	}
	return checks
}

func doctorRequest(ctx context.Context, client *http.Client, method, target string, body []byte, result any, headers ...*http.Header) error {
	request, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	for _, destination := range headers {
		*destination = response.Header
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned HTTP %d; check gateway logs (request ID %s)", request.URL.Path, response.StatusCode, response.Header.Get("X-Request-ID"))
	}
	const maxDiagnosticBytes = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(response.Body, maxDiagnosticBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxDiagnosticBytes {
		return errors.New("diagnostic response exceeds 1 MiB")
	}
	return json.Unmarshal(data, result)
}

func doctorResult(check doctorCheck) (status, message string) {
	switch {
	case check.err != nil:
		return "FAIL", terminalValue(check.err.Error())
	case check.info:
		return "INFO", terminalValue(check.detail)
	default:
		return "PASS", terminalValue(check.detail)
	}
}

func printDoctorJSON(output io.Writer, checks []doctorCheck) error {
	type result struct {
		Name    string `json:"name"`
		Status  string `json:"status"`
		Message string `json:"message"`
		Action  string `json:"action,omitempty"`
	}
	report := struct {
		Passed bool     `json:"passed"`
		Checks []result `json:"checks"`
	}{Passed: true, Checks: make([]result, 0, len(checks))}
	for _, check := range checks {
		status, message := doctorResult(check)
		entry := result{Name: check.name, Status: status, Message: message}
		if check.err != nil {
			report.Passed = false
			entry.Action = check.action
			if entry.Action == "" {
				entry.Action = "Review the reported error and the gateway or service configuration."
			}
		}
		report.Checks = append(report.Checks, entry)
	}
	if err := json.NewEncoder(output).Encode(report); err != nil {
		return err
	}
	if !report.Passed {
		return errors.New("diagnostic checks failed; see the report above")
	}
	return nil
}

func printDoctorChecks(output io.Writer, checks []doctorCheck) error {
	failed := false
	for _, check := range checks {
		status, detail := doctorResult(check)
		failed = failed || check.err != nil
		if _, err := fmt.Fprintf(output, "%s  %s: %s\n", status, check.name, detail); err != nil {
			return err
		}
	}
	if failed {
		return errors.New("diagnostic checks failed; see the report above")
	}
	_, err := fmt.Fprintln(output, "Diagnostics passed. Inference is checked only with --probe MODEL.")
	return err
}
