package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/pflag"

	"github.com/harness-gateway/harness-gateway/internal/adapters/inbound/openai"
	"github.com/harness-gateway/harness-gateway/internal/adapters/outbound/codex"
	"github.com/harness-gateway/harness-gateway/internal/adapters/outbound/copilot"
	"github.com/harness-gateway/harness-gateway/internal/application"
	"github.com/harness-gateway/harness-gateway/internal/buildinfo"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "doctor" {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := doctorCommand(ctx, os.Args[2:], os.Stdout); err != nil && !errors.Is(err, pflag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "doctor:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && (os.Args[1] == "service" || os.Args[1] == "status" || os.Args[1] == "logs") {
		args := os.Args[1:]
		if args[0] == "service" {
			args = args[1:]
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := serviceCommand(ctx, args, os.Stdout); err != nil && !errors.Is(err, pflag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "service:", err)
			os.Exit(1)
		}
		return
	}
	options, err := parseOptions(os.Args[1:], os.Stderr)
	if errors.Is(err, pflag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\nRun 'harness-gateway --help' for usage.\n", err)
		os.Exit(2)
	}
	if options.version {
		fmt.Println(buildinfo.String())
		return
	}
	logger := newLogger(os.Stderr, options.logFormat)
	if err := run(options, logger); err != nil {
		logger.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}

type options struct {
	address, harnesses, directory string
	logFormat                     string
	codexPath, copilotPath        string
	codexModel, copilotModel      string
	codexPathSet, copilotPathSet  bool
	timeout                       time.Duration
	concurrency                   int
	version                       bool
	help, phaseTiming             bool
}

func parseOptions(args []string, output io.Writer) (options, error) {
	var options options
	flags := gatewayFlags(&options, output, "harness-gateway", "text")
	flags.BoolVar(&options.phaseTiming, "phase-timing", false, "include completion phase durations in request logs")
	err := parseGatewayFlags(flags, &options, args)
	return options, err
}

func gatewayFlags(options *options, output io.Writer, command, defaultLogFormat string) *pflag.FlagSet {
	flags := pflag.NewFlagSet(command, pflag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		fmt.Fprintf(output, "Usage: %s [options]\n", command)
		if command == "harness-gateway" {
			fmt.Fprintln(output, "       harness-gateway service <command> [options]")
			fmt.Fprintln(output, "       harness-gateway <status|logs> [options]")
			fmt.Fprintln(output, "       harness-gateway doctor [options]")
		}
		fmt.Fprintln(output, "\nOptions:")
		flags.PrintDefaults()
	}
	flags.BoolVarP(&options.help, "help", "h", false, "show this help")
	flags.BoolVarP(&options.version, "version", "v", false, "print version and build identity")
	flags.StringVarP(&options.address, "listen", "l", "127.0.0.1:8789", "loopback HTTP listen address")
	flags.StringVarP(&options.harnesses, "harnesses", "H", "codex,copilot", "comma-separated enabled harnesses, or auto")
	flags.StringVarP(&options.directory, "directory", "d", ".", "working directory for CLI requests")
	flags.DurationVarP(&options.timeout, "timeout", "t", 3*time.Minute, "maximum duration of a completion")
	flags.IntVarP(&options.concurrency, "concurrency", "c", 2, "maximum simultaneous completions")
	flags.StringVar(&options.logFormat, "log-format", defaultLogFormat, "log format: text or json (JSON disables the terminal startup panel)")
	flags.StringVar(&options.codexPath, "codex-path", "codex", "Codex CLI executable")
	flags.StringVar(&options.copilotPath, "copilot-path", "copilot", "Copilot CLI executable")
	flags.StringVar(&options.codexModel, "codex-model", "", "native Codex model (empty uses CLI default)")
	flags.StringVar(&options.copilotModel, "copilot-model", "", "native Copilot model (empty uses CLI default)")
	return flags
}

func parseGatewayFlags(flags *pflag.FlagSet, options *options, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	options.codexPathSet = flags.Changed("codex-path")
	options.copilotPathSet = flags.Changed("copilot-path")
	if options.help {
		flags.Usage()
		return pflag.ErrHelp
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}
	if options.logFormat != "text" && options.logFormat != "json" {
		return errors.New("log-format must be text or json")
	}
	return nil
}

// prepareGateway resolves configuration without starting CLIs or using credentials.
func prepareGateway(options options) (string, []application.Backend, []harnessStatus, error) {
	directory, err := filepath.Abs(options.directory)
	if err != nil {
		return "", nil, nil, err
	}
	info, err := os.Stat(directory)
	if err != nil {
		return "", nil, nil, err
	}
	if !info.IsDir() {
		return "", nil, nil, errors.New("directory must be a directory")
	}
	backends, harnesses, err := prepareBackends(options, directory)
	return directory, backends, harnesses, err
}

// prepareBackends also supports service installation before systemd creates its
// runtime workspace. No harness is started while resolving this configuration.
func prepareBackends(options options, directory string) ([]application.Backend, []harnessStatus, error) {
	if err := loopbackAddress(options.address); err != nil {
		return nil, nil, err
	}
	if options.timeout <= 0 || options.concurrency < 1 {
		return nil, nil, errors.New("timeout and concurrency must be positive")
	}
	automatic := strings.TrimSpace(options.harnesses) == "auto"
	names := strings.Split(options.harnesses, ",")
	if automatic {
		names = []string{"codex", "copilot"}
	}
	var backends []application.Backend
	var harnesses []harnessStatus
	seen := map[string]bool{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if seen[name] {
			return nil, nil, fmt.Errorf("duplicate harness %q", name)
		}
		seen[name] = true
		var path, model string
		var explicitPath bool
		switch name {
		case "codex":
			path, model, explicitPath = options.codexPath, options.codexModel, options.codexPathSet
		case "copilot":
			path, model, explicitPath = options.copilotPath, options.copilotModel, options.copilotPathSet
		default:
			return nil, nil, fmt.Errorf("unknown harness %q", name)
		}
		resolved, err := exec.LookPath(path)
		if err != nil {
			if automatic && !explicitPath && errors.Is(err, exec.ErrNotFound) {
				continue
			}
			return nil, nil, fmt.Errorf("find %s CLI %q: %w", name, path, err)
		}
		resolved, err = filepath.Abs(resolved)
		if err != nil {
			return nil, nil, err
		}
		backend := application.Backend{Model: application.Model{ID: name, Provider: name}}
		switch name {
		case "codex":
			backend.Harness = &codex.Harness{Path: resolved, Model: model, Directory: directory}
		case "copilot":
			backend.Harness = &copilot.Harness{Path: resolved, Model: model, Directory: directory}
		}
		backends = append(backends, backend)
		harnesses = append(harnesses, harnessStatus{name: name, executable: resolved, model: model})
	}
	if len(harnesses) == 0 {
		return nil, nil, errors.New("no Codex or Copilot CLI found; install one on PATH or specify --codex-path or --copilot-path")
	}
	return backends, harnesses, nil
}

func skippedHarnesses(selection string, harnesses []harnessStatus) []string {
	if strings.TrimSpace(selection) != "auto" {
		return nil
	}
	var skipped []string
	for _, name := range []string{"codex", "copilot"} {
		if !slices.ContainsFunc(harnesses, func(harness harnessStatus) bool { return harness.name == name }) {
			skipped = append(skipped, name)
		}
	}
	return skipped
}

func run(options options, logger *slog.Logger) error {
	restoreDiagnostics := routeLibraryDiagnostics(logger)
	defer restoreDiagnostics()
	directory, backends, harnesses, err := prepareGateway(options)
	if err != nil {
		return err
	}
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root, cancelRequests := context.WithCancelCause(context.Background())
	defer cancelRequests(context.Canceled)
	server := &http.Server{
		Addr:              options.address,
		Handler:           openai.NewWithPhaseTiming(application.New(backends, options.concurrency), options.timeout, logger, options.phaseTiming),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
		BaseContext: func(net.Listener) context.Context { return root },
	}
	listener, err := listenLoopback(options.address)
	if err != nil {
		return err
	}
	// The listener can serve while CLI versions are being identified.
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	defer server.Close()

	for _, name := range skippedHarnesses(options.harnesses, harnesses) {
		logger.Info("Harness CLI skipped by auto selection; executable not found", "harness", name)
	}
	harnesses = identifyHarnessVersions(signals, harnesses)
	if signals.Err() == nil {
		for _, harness := range harnesses {
			if harness.versionError != nil {
				logger.Warn("Harness CLI version unavailable", "harness", harness.name, "executable", harness.executable, "error", harness.versionError)
			}
		}
		// Keep the complete invocation record used by Linux service diagnostics.
		startup := startupStatus{baseURL: "http://" + listener.Addr().String(), directory: directory, timeout: options.timeout, concurrency: options.concurrency, harnesses: harnesses}
		if err := reportStartup(os.Stderr, logger, options.logFormat, startup); err != nil {
			return errors.Join(err, server.Close())
		}
	}
	select {
	case err := <-stopped:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-signals.Done():
		logger.Info("Harness-Gateway shutting down")
		cancelRequests(openai.ErrShuttingDown)
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		logger.Info("Harness-Gateway stopped")
		return nil
	}
}

func loopbackAddress(address string) error {
	_, err := numericLoopbackAddress(address)
	return err
}

// Resolve the accepted localhost spelling ourselves: a system resolver must
// never choose the interface for this unauthenticated listener or diagnostics.
func numericLoopbackAddress(address string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	if !net.ParseIP(host).IsLoopback() {
		return "", errors.New("this unauthenticated gateway requires a loopback listen address")
	}
	return net.JoinHostPort(host, port), nil
}

func listenLoopback(address string) (net.Listener, error) {
	address, err := numericLoopbackAddress(address)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	if bound, ok := listener.Addr().(*net.TCPAddr); !ok || !bound.IP.IsLoopback() {
		return nil, errors.Join(errors.New("listener did not bind a loopback address"), listener.Close())
	}
	return listener, nil
}
