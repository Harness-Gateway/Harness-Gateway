# Changelog

## v0.1.15

- Add opt-in auto selection for installed harnesses and pin the resulting configuration in user services.
- Add a cache-only model catalog and show its results on playground startup without taking CLI capacity.
- Add a Python SDK example with fixture acceptance for streaming, errors, and cancellation.
- Build and verify checksummed native archives for Linux, macOS, and Windows.

## v0.1.14 - 2026-12-11

- Support Copilot CLI protocol v4 using Microsoft Copilot SDK for Go v2.
- Keep healthy providers discoverable when a peer’s model discovery fails.
- Add optional per-CLI protocol diagnostics and run the latest-CLI canary on release tags.
- Test real systemd service upgrades and rollbacks across the previous release and the candidate.
- Benchmark mixed-provider load against installed gateways with optional Linux RSS sampling.

Authenticated Windows inference remains an accepted qualification limit.

## v0.1.13 - 2026-11-09

- Confirm macOS zombie-only groups across their bounded exit transition before
  classifying cleanup EPERM, preserving real permission errors and owned identity.
- Give acceptance descendants TERM grace after independent command-leader exit,
  preserving command status and process-group ownership until cleanup finishes.
- Retire browser-acceptance gateways on targeted Unix SIGINT/SIGTERM, retain interrupted
  diagnostics, and remove temporary files even if browser cleanup fails.
- Continue foreground doctor version checks for available CLIs when another
  enabled executable is missing; retain overall failure and HTTP diagnostics.
- Treat Copilot aborted idle events as backend failures, including events before
  Send acknowledgement; preserve partial SSE error semantics and cleanup/recovery.
- Keep acceptance command groups owned through graceful TERM and forced cleanup,
  and use the shared lifecycle owner for cancellation and gateway shutdown.
- Format first-text latency as a readable duration in JSON journal output,
  including zero latency. Record known-field case-insensitive JSON decoding as
  an accepted compatibility limit; canonical schema property names stay unchanged.
- Pin localhost listener and diagnostic addresses to numeric loopback endpoints,
  and verify the bound listener before serving the unauthenticated API.
- Close Copilot transport on cancellation before retiring the SDK after its
  active operations return; cover canceled discovery and session creation.
- Keep Unix process-group identity reserved until termination by observing
  exit before reaping. Use Linux WNOWAIT and macOS exit notifications; retain
  Windows Job Object ownership. Cover delayed cleanup and externally reaped IDs.
- Validate the manager-selected service fragment before diagnostic CLI/HTTP
  probes, using the same ownership rule as lifecycle mutations.
- Ignore inherited CDPATH when resolving relative installer destinations.
- Preserve null in nullable OpenAPI enums, document accepted optional nulls and
  health origin behavior, regenerate API artifacts, and validate real SSE chunks
  and request forms with strict enum constraints.

## v0.1.12 - 2026-11-08

- Fix a Unix regression-fixture cleanup race: accept an already exited child
  when termination races its exit, matching production process-group cleanup.
  Add an already-reaped-child regression and stress the containment scenarios.
- Include the diagnostics, observability, backlog-budget, ownership, schema,
  and Windows public-install verification changes described under v0.1.11.
  The v0.1.11 tag remains unchanged; its GitHub release was withheld after this
  test-cleanup failure during final main-branch qualification.

Authenticated Windows inference remains an explicitly accepted qualification
limit; Windows native installs and HTTP/protocol fixtures are verified in CI.

## v0.1.11 - 2026-11-08

- Verify privately installed Windows gateway executables through 24 HTTP fixture
  checks before publication, and verify public tagged Go installs on Windows with
  module/checksum provenance and the same HTTP checks. Keep Bash verification on
  Linux/macOS and use owned Job Object cleanup for Windows smoke processes.
- Bound Copilot's combined SDK/gateway event backlog to 128 MiB of serialized
  frame bytes per operation, reserving bytes before payload/SDK allocation and
  releasing them as events are consumed. Stop excessive backlogs explicitly,
  including ignored subagent payloads, and cover blocked consumers and recycling.
- Define and test foreground Unix cleanup as an owned process-group guarantee;
  detached groups/sessions require external containment. Extend real systemd
  lifecycle checks to cover detached helpers in the service cgroup on stop,
  restart, and main-process crash.
- Reproduce the full OpenAPI projection in Linux/macOS/Windows CI from a
  compressed, checksum-pinned official upstream input before generating Go types.
- Fix Copilot pre-acknowledgement event deadlocks and blocked-send cleanup,
  installer symlink paths containing PATH separators, acceptance interruption
  cleanup, manager-loaded service ownership checks, and nullable stream-option
  schema agreement. Add regressions for all five EGM findings.
- Add `doctor` for configuration, CLI version, health, and model-discovery
  diagnostics, with current-invocation service inspection and an explicit
  `--probe MODEL` inference option. Bound requests and version checks without
  changing service settings.
- Correlate completion and model-discovery requests before validation and origin
  checks. Log final outcomes, actual HTTP status, total duration, and time to
  first nonempty backend text, including cancellation and streaming failures.
- Preserve zero-duration text timings on coarse clocks and retain recorded
  failures during later request cancellation. Cover terminal SSE write failures.
- Run diagnostic CLI version checks in the selected working directory, require
  assistant text for inference probes, and continue independent HTTP diagnostics
  after an unsuccessful health check when the shared deadline permits.

Qualification limit: Windows has automated launcher, protocol, storage, and
gateway regression coverage. Authenticated Windows inference remains unverified
for this release; publication accepts that documented acceptance limit.

## v0.1.10 - 2026-11-07

- Bypass the module proxy for Bash `--version dev` installs and document direct
  Go development installs, preventing cached branch queries from silently
  reinstalling an older snapshot. Keep configured proxies for tagged installs.
- Replace native `service status` output with a gateway dashboard using the
  inspected service's startup metadata and current systemd state. Add `status`
  and `logs` shortcuts, readable recent/followed journal output, and raw modes.
  Record harness paths/model defaults for complete dashboards; retain support
  for older JSON/text startup records and mark unavailable details explicitly.
- Change the default loopback listener to `127.0.0.1:8789` to avoid the common
  Spring Boot port 8080. Update CLI help, service generation, and Spring AI
  examples. Explicit listeners and existing installed units keep their settings.

## v0.1.9 - 2026-11-07

- Add `service start`, `stop`, `restart`, `status`, `enable`, and `disable`
  commands for the managed systemd user unit, with `--now` for enable/disable.
  Preserve status/error output and exercise the commands in real service CI.
- Default Linux service installations to a private systemd runtime workspace
  at `%t/harness-gateway/work`, cleaned on stop, restart, and crash recovery.
  Preserve explicit service directories and the foreground current-directory
  default. Validate both service modes through real systemd lifecycle tests.

## v0.1.8 - 2026-11-07

- Add opt-in Linux systemd user-service install/uninstall commands, dry-run unit
  generation, explicit executable/PATH and working-directory configuration, JSON
  journal logging, bounded restart, and graceful cgroup cleanup. Protect foreign
  units and preserve user drop-ins; enablement and lingering remain explicit.
- Exercise real service start, stop, restart, crash recovery, buffered/SSE
  requests, and CLI cleanup in an isolated GitHub Actions user account.
- Reject missing Bash installer option values before creating directories,
  invoking Go, or modifying Bash settings; retain explicit paths to directories
  whose names start with a dash.
- Preserve stdout diagnostics from failed public-release verification commands
  while retaining their original exit status.
- Add public Go/Bash release verification with checksum and tag provenance,
  identical-binary checks, fixture HTTP smoke tests, and a Linux/macOS release
  workflow that also runs Spring AI acceptance against the installed artifact.
- Extend live Spring AI acceptance with blocking and streaming requests using
  discovered native model IDs, explicit selection, and response-model assertions.

## v0.1.7 - 2026-11-07

- Add concurrent HTTP model-discovery shutdown regressions and real-time catalog
  expiry, failed-refresh, and concurrent-recovery checks for both harnesses.
- Apply browser origin protection to model discovery GET/HEAD requests, including
  cached catalogs, while retaining same-origin Scalar and headerless CLI clients.
- Cache successful model catalogs for 30 seconds and share one bounded refresh
  across concurrent callers. Preserve independent cancellation, stop abandoned
  refreshes, and retain global CLI concurrency limits on cache misses.
- Exercise discovery expiry, cancellation, failures, abnormal worker exits,
  concurrent Java HTTP clients, and cold/warm browser-origin protection.
- Publish descendant-test PID markers atomically so cancellation cannot expose
  partially written PID data.
- Isolate Copilot request state in private temporary directories and disable the
  shared session store; remove state after stopping the CLI, including cancellation,
  crashes, failed session creation, and cleanup failures.
- Exercise persisted fixture state across failure paths and real installed Copilot
  storage isolation using an offline local mock provider without account credentials.
- Add a separate daily/manual compatibility canary for current public Codex/Copilot
  releases on Linux, macOS, and Windows, retaining resolved versions and test logs.
- Probe Copilot versions with `--no-auto-update`, matching the bundled runtime
  used for requests instead of reporting a newer cached runtime.

## v0.1.6 - 2026-11-06

- Retire Copilot SDK session event consumers before deleting completed sessions;
  bound detach cleanup and preserve compatibility with CLIs lacking that method.
- Expand the local Spring AI contract suite with deterministic request forwarding,
  model/reasoning overrides, response metadata, memory isolation, client timeouts,
  retry counts, and validation of unsupported options and wire features.
- Add opt-in Linux Spring AI soak testing with retained CSV samples for gateway
  RSS, post-GC heap/objects, goroutines, descriptors, and CLI process cleanup.
- Retain gateway diagnostics on failed/interrupted acceptance runs and add
  `--output-dir` for per-run logs; upload Spring AI reports, gateway logs, and soak
  CSV traces as CI artifacts.
- Add bounded Go fuzzing for Copilot framing and bridge authentication, with
  discovered regression inputs retained in CI.
- Test pinned real Codex/Copilot npm packages on Linux, macOS, and Windows without
  credentials or inference; keep installed-version assertions aligned with pins.
- Stabilize live Spring AI prompts and accept native final-only streaming while
  controlled fixtures retain incremental-delivery checks.
- Report early gateway exit status and launcher test deadlines clearly, and
  repeat Windows launcher integration checks in CI.

## v0.1.5 - 2026-11-06

- Accept an existing gateway executable in the Spring AI acceptance runner with `--gateway-binary`; run CI acceptance against a private Go-installed binary.
- Test versioned Go installation outside the checkout on Linux, macOS, and Windows, independently of the Unix Bash installer.
- Bound CI jobs and cancel superseded branch/PR runs without cancelling immutable tag runs.
- Support Windows `.cmd`/`.bat` CLI entry points through the shared owned-process launcher, and use Node.js consistently for `.js` entry points and version probes.
- Exercise Codex/Copilot protocol and lifecycle tests through native Windows batch shims, including paths with spaces, Unicode, and shell metacharacters.
- Add opt-in real-package version/protocol smoke tests and a credential-free Windows CI job with pinned Codex/Copilot npm packages.

## v0.1.4 - 2026-11-06

- Stop SSE output after a transport failure without renewing the write deadline for an error frame.
- Confirm process-group disappearance before suppressing macOS's transient zombie-group permission error during cleanup.
- Require Go 1.27.3 or newer and check reachable Go vulnerabilities in CI.
- Reject non-loopback Host headers and cross-origin browser completion requests;
  preserve unauthenticated curl, Spring AI, and same-origin Scalar clients.
- Preserve request timeout and cancellation causes when a CLI returns a transport
  error, including Codex blocked on stdin writes.
- Allow JSON-escaped Codex frames within the 16 MiB decoded assistant-text limit
  while keeping a bounded wire-frame size; deduplicate repeated final messages.
- Return sanitized HTTP 400 errors for explicit structured completion-parameter
  rejections, preserving generic CLI failures as HTTP 502.
- Warn when an earlier PATH entry shadows the binary installed by setup.sh.
- Share process-tree ownership across harnesses and CLI version probes, stopping
  descendants through Unix process groups and Windows Job Objects.
- Detect Codex parent exit promptly while draining buffered output, including
  crashes where a child retains stdout; preserve partial SSE text before errors.
- Guard Copilot frame and header sizes before SDK parsing through a private,
  token-authenticated loopback bridge; retain the official SDK for operations.
- Consume bridge credentials before the CLI handshake for installed-version
  compatibility, and use fixed copy buffers to avoid retained splice-pool pipes.
- Route standard-log library diagnostics through the configured logger, classify
  the benign SDK closed-writer message as debug, and retain unexpected errors.
- Add Linux, macOS, and Windows Go CI, Unix Spring AI acceptance, and a real-browser
  regression for cross-origin no-CORS requests.

## v0.1.3 - 2026-11-06

- Redirect the gateway root (`/`) to the interactive API documentation at `/docs`.
- Return HTTP 413 when trailing whitespace exceeds the 1 MiB request limit,
  including streamed request bodies.
- Return OpenAI-style HTTP 405 errors with an `Allow` header for unsupported
  methods on API endpoints; unknown paths retain HTTP 404 errors.
- Return HTTP 503 with `gateway_shutting_down` when shutdown interrupts model
  discovery, and stop the discovery CLI before the gateway exits.
- Log expected model-discovery capacity rejections and shutdown interruptions
  at informational level; retain error logs for CLI failures and timeouts.

## v0.1.2 - 2026-11-06

- Add an embedded Scalar interface at `/docs` for model discovery and buffered
  or streaming chat requests, including cancellation. UI assets load locally
  without a CDN, hosted request proxy, or API key.
- Serve the generated OpenAPI document at `/openapi.json`, with supported
  endpoints, request constraints, error responses, and examples for both harnesses.
- Display a terminal startup panel with version and build identity, API and
  documentation URLs, working directory, and request limits.
- Show enabled harnesses in a responsive table with installed CLI versions,
  configured default models, and resolved executable paths. Version probes run
  in parallel with bounded output and timeouts; failures allow startup.
- Add `--log-format json` and installed CLI versions in structured startup logs.
- Preserve cancellation during Copilot session cleanup so a disconnected request
  does not produce a misleading inference-failure log.
- Add browser acceptance tests for streaming, cancellation, process cleanup,
  capacity recovery, errors, custom ports, and mobile rendering. CI also validates
  the OpenAPI document and generated API types. Browser CI uses the pinned
  headless shell with bounded installation and test durations.

## v0.1.1

- Align repository, module, installation commands, and executable naming.
- Use double dashes for long CLI options and single-letter short aliases.

## v0.1.0

- Initial local OpenAI-compatible gateway for authenticated Codex and Copilot
  CLIs, with model discovery, buffered and streaming chat, reasoning effort,
  cancellation, and Spring AI integration.
