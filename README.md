# Harness-Gateway

A local, single-user Go gateway that exposes authenticated Codex and GitHub
Copilot CLIs through an OpenAI-compatible text Chat Completions API. It works
with Spring AI's OpenAI integration for blocking and streaming chat.

The gateway starts its own local CLI subprocesses, using the same OS user's
existing login and environment. It does not attach to an interactive terminal
session. No provider API key or gateway authentication is needed.

## Quickstart

Download the [v0.1.15 archive](https://github.com/Harness-Gateway/Harness-Gateway/releases/tag/v0.1.15)
for your OS and architecture. Verify it against `SHA256SUMS`, then extract the
executable and add its directory to `PATH`. The archive runs without Go.
See [Install](#install) for checksum commands and source installation.

Install the CLI you want to use, then sign in as the same OS user who will run
the gateway. The [CI-tested versions](.github/tested-cli-versions.env) file lists
the versions to use if you need to pin a launcher.

| Harness | CLI package | Sign in |
| --- | --- | --- |
| Codex | `@openai/codex` | Run `codex login` and finish sign-in |
| Copilot | `@github/copilot` | Run `copilot`, enter `/login`, then exit |

```bash
harness-gateway --harnesses auto
```

Auto selection uses the CLIs it finds and reports any missing provider. On Windows,
use `.\harness-gateway.exe --harnesses auto` from the directory where you extracted it.

Open [the playground](http://127.0.0.1:8789/playground), select the `codex` or
`copilot` alias, enter **Say hello**, and choose **Send prompt**. The reply
streams as it arrives. Choose **Load native models** whenever you want to select a
specific model from your account. You can also stream in a second terminal
(replace `codex` with `copilot` for Copilot).

```bash
curl --fail-with-body -N http://127.0.0.1:8789/v1/chat/completions -H 'Content-Type: application/json' -d '{"model":"codex","messages":[{"role":"user","content":"Say hello"}],"stream":true}'
```

| If you see | Try |
| --- | --- |
| CLI executable missing | Install it, add it to PATH, or pass its full path with `--codex-path` or `--copilot-path`. With one CLI installed, start only that harness. |
| Copilot protocol mismatch | Run `harness-gateway doctor --local --harnesses copilot`. Install the CI-tested Copilot version and restart the gateway. This release expects protocol v4. |
| Model unavailable | Check that the alias is enabled, verify CLI sign-in and model access, and try another model from **Load native models**. If an alias has an explicit default, update its `--codex-model` or `--copilot-model` setting and restart. |
| Port already in use | Start with `--listen 127.0.0.1:8790` and use the playground URL printed at startup. |

See the [Codex sign-in reference](https://learn.chatgpt.com/docs/developer-commands?surface=cli#codex-login)
and the [Copilot sign-in guide](https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/authenticate-copilot-cli).

## Install

### Prebuilt archives

Download the archive and `SHA256SUMS` from the
[release page](https://github.com/Harness-Gateway/Harness-Gateway/releases/tag/v0.1.15).
Use the archive suffix that matches your system.

| OS | Architecture suffix | Archive type |
| --- | --- | --- |
| Linux | `linux_amd64`, `linux_arm64` | `.tar.gz` |
| macOS | `darwin_amd64`, `darwin_arm64` | `.tar.gz` |
| Windows | `windows_amd64` | `.zip` |

Calculate the selected archive's hash with `sha256sum ARCHIVE` on Linux,
`shasum -a 256 ARCHIVE` on macOS, or
`Get-FileHash -Algorithm SHA256 ARCHIVE` in PowerShell. Compare it to the line
for that filename in `SHA256SUMS`. Run `harness-gateway --version` after
extraction to confirm the version, commit, and platform.

### Source installation

Use Go 1.27.3+ and the module package path, without `https://`:

```bash
go install github.com/harness-gateway/harness-gateway/cmd/harness-gateway@v0.1.15
```

This installs the command **`harness-gateway`** into `GOBIN`, or into
`$GOPATH/bin` (usually `~/go/bin`) when `GOBIN` is unset. Add that directory to
your `PATH`. Use the exact lower-case module path shown above.

To install a development snapshot:

```bash
GOPROXY=direct go install github.com/harness-gateway/harness-gateway/cmd/harness-gateway@dev
```

Tagged installs require the corresponding Git tag to be published. Development
installs need no release. `GOPROXY=direct` resolves the moving `dev` branch from
Git instead of a potentially stale proxy result; it applies only to this command
and does not disable checksum verification. Git must be installed. Run
`harness-gateway --version` to see the installed snapshot's commit/pseudo-version.
Restart a running service after updating its executable.

For Bash, the convenience script installs the command into `GOBIN` or
`~/.local/bin`, and adds the directory to `~/.bashrc` once if needed:

```bash
bash setup.sh

# Install the development branch before a release is published.
bash setup.sh --version dev

# Select another module version or destination; avoid editing ~/.bashrc.
bash setup.sh --version v0.1.15 --bin-dir "$HOME/.local/bin" --no-path
```

Without `--version`, the script selects `v0.1.15`. It requires Go to be installed.
With `--version dev`, it also requires Git and bypasses the module proxy for that
installation so the branch resolves freshly. Tagged installs keep your configured
proxy settings.
Both `--version` and `--bin-dir` require a value; another option is rejected as
a missing value before installation. For directory names starting with `-`, use
an explicit relative or absolute path, such as `./--my-bin`.
It prints an export command for the current terminal; changing `~/.bashrc`
affects future Bash sessions. Existing CLI authentication stays managed by Codex
and Copilot. If another `harness-gateway` earlier on `PATH` shadows the installed
binary, setup prints its location and the export command to select this installation.
Install the release without cloning the repository:

```bash
curl -fsSL https://raw.githubusercontent.com/Harness-Gateway/harness-gateway/v0.1.15/setup.sh | bash
```

To download and inspect the script before running it:

```bash
curl -fsSL https://raw.githubusercontent.com/Harness-Gateway/harness-gateway/v0.1.15/setup.sh -o /tmp/harness-gateway-setup.sh
bash /tmp/harness-gateway-setup.sh
```

## Run

Enable at least one signed-in CLI. The default configuration requires both.
Use `--harnesses auto` to select the CLIs installed on PATH, or provide an
explicit comma-separated list to require those providers. Auto selection checks
for executables. Use `harness-gateway doctor --local --harnesses auto` to check
their protocol handshakes, and send a prompt to exercise inference. An invalid
explicit `--codex-path` or `--copilot-path` fails startup under auto selection.
Go 1.27.3+ is needed for source installation and development. Prebuilt binaries
run independently of Go. Harness-Gateway v0.1.15 requires a protocol-v4 Copilot CLI. If you are running v0.1.13
with a protocol mismatch, install `@github/copilot@1.0.105` into a separate npm
prefix and pass the full launcher path via `--copilot-path`.

```bash
harness-gateway
```

The release version is **v0.1.15**. See [release notes](CHANGELOG.md). To build a
local executable and inspect its version, source revision, and platform:

```bash
go build -o harness-gateway ./cmd/harness-gateway
./harness-gateway --version
```

Version output works without either harness CLI installed. Builds from modified
sources include `+dirty` in their revision; release binaries use a clean checkout.

The default listener is `http://127.0.0.1:8789` from v0.1.10; earlier releases
used port 8080. Only loopback listen addresses are accepted. The `localhost`
spelling is pinned to `127.0.0.1` for listening and diagnostics, without DNS
resolution; use `[::1]:PORT` for IPv6 loopback. `GET /v1/models`
discovers the CLIs' native model catalogs and returns IDs such as
`codex/<native-model-id>` and `copilot/<native-model-id>`.
Use one of these IDs in a completion's `model` field to select that exact model.
The short aliases `codex` and `copilot` remain available for each CLI's configured
default. CLI authentication remains managed by the CLI.

```bash
# Enable a single harness, set its native model and working directory.
harness-gateway --harnesses codex --codex-model YOUR_CODEX_MODEL --directory /path/to/project

# Set a native model for each of the two model aliases.
harness-gateway --codex-model YOUR_CODEX_MODEL --copilot-model YOUR_COPILOT_MODEL
```

Use `--help` (or `-h`) for executable paths, listen address, timeout (default `3m`), and
concurrency (default `2`). The gateway passes a read-only sandbox and never-approve
policy to Codex. Copilot's SDK session has an empty tool allowlist and rejects
permission requests. Interactive questions and client-defined tools are unsupported.

Long options use `--`; their short aliases use `-` followed by one letter:

| Short | Long | Purpose |
| --- | --- | --- |
| `-h` | `--help` | Show help |
| `-v` | `--version` | Print version and build identity |
| `-l` | `--listen` | Set the loopback listen address |
| `-H` | `--harnesses` | Select required harnesses or use `auto` |
| `-d` | `--directory` | Set the CLI working directory |
| `-t` | `--timeout` | Set the completion timeout |
| `-c` | `--concurrency` | Set the maximum simultaneous completions |
| — | `--log-format` | Choose `text` (default) or `json` logs |
| — | `--codex-path` | Select the Codex executable |
| — | `--copilot-path` | Select the Copilot executable |
| — | `--codex-model` | Set the default Codex model |
| — | `--copilot-model` | Set the default Copilot model |

For example, `harness-gateway -l 127.0.0.1:8090` is equivalent to
`harness-gateway --listen 127.0.0.1:8090`. Both `--option value` and
`--option=value` are accepted. Single-dash long spellings such as `-listen`
and `-version` are not supported; use `-l`/`--listen` and `-v`/`--version`.

The `--codex-model` and `--copilot-model` flags configure the short aliases only;
an explicit namespaced model ID overrides that default for its request. Discovery
uses Codex's documented `model/list` with pagination and the Copilot SDK's
`ListModels`. Hidden Codex models, models without text input, and explicitly
disabled Copilot models are omitted. Account permissions still determine whether
inference is available. Successful catalogs are cached per provider for 30
seconds. Concurrent requests share a refresh and one CLI capacity slot. The
refresh is bounded to 20 seconds, divided across the enabled providers. A full
gateway returns HTTP 429 for refreshes. When a provider fails, fresh models from
healthy providers remain available and the response identifies the failed
providers in `X-Harness-Gateway-Degraded-Providers`. If every provider fails,
the gateway returns an error. Each caller can cancel independently, and the last
caller waits for cleanup. Responses use `Cache-Control: no-store`.

Use `GET /v1/models?discovery=cache` to read configured aliases and native IDs
from successful catalogs without launching a CLI or waiting for refresh.
`X-Harness-Gateway-Catalog-State` reports each enabled provider as `fresh`
(within 30 seconds), `stale` (up to five minutes after the last success), or
`unavailable`. Unavailable providers contribute their alias only.
The playground uses this mode when it opens. **Load native models** requests
normal discovery, which shares the completion concurrency budget.

```bash
curl http://127.0.0.1:8789/v1/models

curl --fail-with-body --max-time 45 -sS http://127.0.0.1:8789/v1/chat/completions -H 'Content-Type: application/json' -d '{"model":"codex","messages":[{"role":"user","content":"Say hello"}]}'

curl --fail-with-body --max-time 45 -N http://127.0.0.1:8789/v1/chat/completions -H 'Content-Type: application/json' -d '{"model":"copilot","messages":[{"role":"user","content":"Say hello"}],"stream":true}'
```

Paste each curl command as one complete line. If Bash shows a `>` prompt, it is
waiting for an unfinished quote or line continuation; press Ctrl+C and paste the
complete command again. Normal chat waits for the full reply. Streaming emits
an initial role-only chunk after model routing and capacity admission, then text
as it arrives, and ends with `data: [DONE]`. Clients can cancel during CLI startup
or before the first text token. Admission failures retain their HTTP 404/429
responses; backend failures after SSE starts are stream errors. The gateway logs
request IDs and durations, and returns the ID in the `X-Request-ID` response header.

`GET /health` reports gateway liveness, not upstream authentication or model
availability. CLI availability is checked at startup; authentication is exercised
when a completion runs. The gateway does not retry failed completions.

On SIGINT or SIGTERM, the gateway cancels active CLI operations and waits for
request cleanup. Interrupted model discovery and buffered completions return HTTP
503 with code `gateway_shutting_down`; established SSE streams emit that error
without a successful finish chunk or `[DONE]`.

Model-discovery capacity rejections (HTTP 429) and shutdown interruptions (HTTP
503) are informational logs; CLI failures and discovery timeouts remain error logs.

## Startup status and logs

In an interactive terminal, startup displays a status panel with the gateway
version and build, repository, actual bound URLs, and a table of enabled harnesses:
installed CLI version, configured default model, and resolved executable. On
narrow terminals, executable paths move below their rows without being clipped.
The panel also shows working directory, concurrency, and timeout, and appears
after the listener binds successfully.

The gateway starts serving as soon as the listener binds. Startup queries each
enabled executable with `--version` (Copilot also receives
`--no-auto-update` to match the runtime used for requests). Checks run in parallel,
are capped at two seconds each, and capture at most 4 KiB of output. Failed or
unrecognized version checks show `unavailable` and log a warning; they do not
prevent startup. Model settings show `CLI default` when no override was supplied.
Startup does not run inference or probe account authentication. Structured startup
logs include a `harness_versions` object for log collectors. The terminal panel
and startup log appear after the bounded version queries so they can include
the complete harness and build identity.

Colors follow terminal detection and are disabled by `NO_COLOR=1` or `TERM=dumb`.
Redirected output retains structured text logs. Use JSON logs for services or
log collectors; this also disables the terminal panel:

```bash
harness-gateway --log-format json
```

Logs go to stderr, including request IDs, durations, failures, and shutdown
events. `harness-gateway --version` prints its build identity to stdout.

Model-discovery and completion requests receive a generated `X-Request-ID` before
origin checks, method checks, or body validation. Client-supplied IDs are not
trusted. Each request has a final `model discovery finished` or `completion
finished` log record with `request_id`, `method`, `path`, `http_status`, `outcome`,
and total `duration`; failures also include a `code` when available. Outcomes are
`success`, `rejected`, `timeout`, `canceled`, `backend_error`, `shutdown`, or
`write_error`. `http_status` is the status actually started (zero if no response
started); an SSE request can have status 200 and a failure outcome.
Completions that receive nonempty backend text also record `time_to_first_text`,
measured from request arrival. The initial role-only SSE chunk does not count.
These timings include backend startup and are durations (nanoseconds in JSON
logs). The summary records contain no prompt or response content.
Zero elapsed time is a valid timing value on coarse platform clocks. Recorded
failures retain their classification if the request context is canceled later;
a response-write failure takes precedence if sending an error response fails.

For foreground performance diagnostics, pass `--phase-timing --log-format json`.
Completion summaries include `phases_ns` for CLI launch and handshake, session
creation, submission to first text, and cleanup when those phases occur. See the
[installed benchmark](tools/benchmark/README.md#mixed-provider-load-against-an-installed-gateway)
for collecting these timings by request ID.

## Diagnostics

Use the diagnostic command against a running gateway:

```bash
harness-gateway doctor
harness-gateway doctor --listen 127.0.0.1:8090 --harnesses codex
harness-gateway doctor --service
harness-gateway doctor --local --harnesses copilot --format=json
```

`--local` checks configured executables, versions, and CLI protocol handshakes
without a running gateway. `--format=json` emits one report with a `passed`
boolean and a `checks` array with name, status, message, and an action for
failures. Text remains the default. Both report formats return a nonzero exit
status when a check fails.

The foreground mode checks the inspecting executable's build identity, local
configuration and CLI versions in the selected working directory, then the
selected listener's `/health` and `/v1/models`. Supply the same harnesses,
executable paths and directory as the foreground gateway when they differ from
defaults. On Linux, `--service` reads
the managed service's current invocation, compares release versions, and checks
its recorded CLI paths and working directory. It reports shell PATH differences
as informational. Build identities are shown separately; matching release
versions do not establish identical binary bytes. Missing current startup data
or an inactive service fails diagnostics without probing a historical listener.

Model discovery can start CLI processes and contact their normal services. It
does not prove authentication or entitlement for inference. Only an explicit
probe performs one completion and uses account allowance:

```bash
harness-gateway doctor --service --probe codex
harness-gateway doctor --probe copilot/NATIVE_MODEL_ID --timeout 2m
```

A failed health check does not suppress discovery or an explicit probe while
their shared deadline permits. Probe success requires a `chat.completion`
response whose first choice contains an assistant message with nonempty text;
it does not perform full response-schema validation.

Checks share a 30-second deadline by default; each CLI version query has at most
20 seconds. Diagnostics return a nonzero exit status for failed checks, preserve
the loopback restriction, bypass HTTP proxy settings, reject redirects, and cap
each JSON response at 1 MiB. They do not change service settings or restart it.

## Linux user service

You can pass `--harnesses auto` to `service install`. Installation resolves the
providers and writes their explicit list and absolute paths into the unit.
Reinstall the unit to select a different set of providers.


Systemd user-service support is opt-in and available from v0.1.8.
The lifecycle commands and runtime workspace default below are available from
v0.1.9; v0.1.8 provides install/uninstall and records the install directory.
Install a persistent executable first; do not use `go run` to install a
service, because its temporary executable will disappear:

```bash
GOBIN="$HOME/.local/bin" go install github.com/harness-gateway/harness-gateway/cmd/harness-gateway@v0.1.15
"$HOME/.local/bin/harness-gateway" service install --listen 127.0.0.1:8789
"$HOME/.local/bin/harness-gateway" service enable --now
```

Run these commands as the same user that logged in to Codex/Copilot, without
`sudo`. Installation writes `~/.config/systemd/user/harness-gateway.service`
(`$XDG_CONFIG_HOME/systemd/user` if configured) and reloads the user manager.
It does not enable or start the service. Existing foreign unit files and symlinks
are never overwritten. If reloading fails, the previous managed file is restored.

Without `--directory`, the service uses `%t/harness-gateway/work`, normally
`/run/user/<uid>/harness-gateway/work`. Systemd creates this private directory
with mode `0700` before starting the gateway and removes it when the service
stops, including on restart or crash recovery. Treat its contents as temporary;
CLI credentials remain in their usual user profile locations. To use a persistent
project directory instead, install with `--directory /absolute/path/to/project`.
An explicit `--directory .` records the install command's current directory.
Running the gateway directly continues to use the current directory by default.

The install command accepts the gateway's normal options: listener, harnesses,
working directory, executable paths, model defaults, timeout, and concurrency.
It resolves enabled CLI executable paths and records the current `PATH`, including
Node.js for npm-based launchers. It does not read `.bashrc` at service startup or
copy credentials. JSON logging is the service default; `--log-format text` is
also supported. The listener remains loopback-only. Preview without writing
files or contacting systemd:

```bash
harness-gateway service install --dry-run
```

Manage the installed service directly from the gateway:

```bash
harness-gateway service status
harness-gateway service logs --follow
harness-gateway service start
harness-gateway service restart
harness-gateway service stop
harness-gateway service enable --now
harness-gateway service disable --now
```

`start`, `stop`, and `restart` change the running state. `enable` and `disable`
change autostart; add `--now` to also start or stop the service. These commands
use `systemctl --user` internally and require the managed unit to be installed.
From v0.1.10, `status` displays a gateway dashboard with service state, autostart,
PID, running version/build, API/docs links, harness versions/settings, directory,
and limits.
It reads the startup journal record for the service invocation being inspected;
it does not launch harnesses or report the inspecting CLI's version as the running
version. Inactive/failed services return a nonzero exit status and identify any
startup metadata as historical. Missing journal metadata is shown as unavailable.
Older running versions did not record harness paths/models; these are marked
`not recorded` until an updated gateway is restarted.

On Linux, `status` and `logs` are also top-level shortcuts:

```bash
harness-gateway status
harness-gateway logs                 # Last 50 journal entries, formatted for reading
harness-gateway logs -f -n 100        # Recent entries, then follow until Ctrl+C
harness-gateway service status --raw # Native systemd status
harness-gateway logs --raw           # Original journal messages, including JSON
```

Readable logs retain timestamps, severity, request IDs, errors, and human-readable
durations. JSON/text application records and systemd messages are supported.
`--lines` accepts 0 to 10000 entries; stopping a follower only stops the viewer.
Use `harness-gateway service --help` or `harness-gateway logs --help` for options.

The service restarts after failure, with a bounded restart rate. A stop or restart
first signals the gateway so it can cancel requests and reap its CLI processes;
systemd forcibly removes any remaining processes after the stop budget. An
explicit stop does not trigger automatic restart. Re-run `service install` to
update settings or executable locations, then explicitly restart the service.
Pass all desired gateway options when reinstalling. For example, move an
existing service to port 8789 (also supported by v0.1.9):

```bash
harness-gateway service install --listen 127.0.0.1:8789
harness-gateway service restart
```

Existing installed units retain their configured directory; to adopt the runtime
workspace, re-run `service install` without `--directory`, then restart.
Application upgrades at the same executable path also require a restart.
An owned runtime directory supplies `TMPDIR`; systemd removes it after service
termination, including temporary Copilot state left by a gateway crash.

Enabling the unit starts it with the user manager, normally at login. To start
the user manager at boot before login and retain it after logout, separately opt
in to lingering (host policy may require administrator authorization):

```bash
loginctl enable-linger "$USER"
loginctl show-user "$USER" --property=Linger
```

The installer never changes lingering. Boot-time operation also requires the
home/project directories, CLI executables, and credential stores to be available;
a locked desktop keyring may still require login/unlocking before inference.
Use `systemctl --user edit harness-gateway.service` for custom environment/profile
settings; match a custom `XDG_CONFIG_HOME` to the user manager's configuration.
No root service, authentication changes, or network exposure is enabled.

Remove the managed unit and its autostart link with:

```bash
harness-gateway service uninstall
```

Uninstall stops and disables the service, removes its managed unit, and reloads
the manager. Custom drop-ins, binaries, CLI profiles and lingering are preserved.

Linux CI tests both default and explicit working directories using a disposable
user and real systemd user manager with Go CLI
fixtures to test install, start, status, enable/disable with and without `--now`,
buffered/SSE requests, restart, crash recovery, stop, subprocess cleanup, and
uninstall. Detached-helper regressions verify that new-session helpers remain
in the service cgroup and exit after stop, restart, and main-process crash; the
existing mixed kill policy allows graceful shutdown before forced cgroup cleanup.
It also checks the autostart target link, readable/raw dashboard and
journal output, current-invocation URLs after restart, and log-follower cleanup.
Unit generation, special-character paths, ownership protection, and rollback have
local regressions. Linux CI also exercises an installed v0.1.13 service, upgrade
to the candidate, and rollback at the same executable path while checking
running build identity, drop-in preservation, and buffered and streaming
requests. An actual host reboot and pre-login credential availability
require separate manual acceptance; CI does not reboot its runner.

## Interactive API

Open **<http://127.0.0.1:8789/docs>** to explore and test the API with the embedded
Scalar interface. Use the configured listener's port if you changed it. The
startup log includes the documentation URL. The OpenAPI document is available
at **`/openapi.json`**. Opening the gateway root (`/`) redirects to `/docs`.

1. Open **Discover available models**, select **Test Request**, and send the
   request to see the CLI aliases and available native model IDs.
2. Open **Create a chat completion** and choose a buffered or streaming example
   for Codex or Copilot. Edit the prompt or copy an exact model ID from discovery.
3. Send the request. Streaming examples set `stream: true`; cancel an active
   request to stop its CLI operation and release gateway capacity.

No API key is needed in the interface. Requests go directly to the same gateway
host and port using the CLIs' existing authentication. The pinned Scalar bundle,
specification, and UI assets are included in the Go binary; loading the interface
requires no npm, CDN, external fonts, or hosted request proxy. Provider inference
still uses the CLIs' normal network connections.

## OpenAI Python SDK

Use `base_url="http://127.0.0.1:8789/v1"`, `api_key="local"`, and
`max_retries=0` with the OpenAI SDK. The CLI handles sign-in. From the
[Python example](examples/python-openai/README.md), install the pinned SDK and
stream a reply with `python chat.py --model codex 'Say hello'`. Use `copilot`
if that is your enabled harness.

## Spring AI

The included acceptance project uses **Java 27**, **Spring AI 2.0.2**, and Spring
Boot **4.1.2** auto-configuration (Spring Framework **7.0.10**), the latest
stable combination verified on 2026-11-05. Configure its OpenAI client to use
the gateway's `/v1` base URL.
For a Spring Boot application with `spring-ai-starter-model-openai`:

```properties
spring.ai.openai.base-url=http://127.0.0.1:8789/v1
spring.ai.openai.api-key=local-placeholder
spring.ai.openai.chat.model=codex
spring.ai.openai.timeout=180s
spring.ai.openai.max-retries=0
spring.ai.openai.chat.stream-usage=true

# This gateway only implements chat. Disable the starter's other model beans.
spring.ai.model.embedding=none
spring.ai.model.image=none
spring.ai.model.audio.speech=none
spring.ai.model.audio.transcription=none
spring.ai.model.moderation=none
```

The placeholder satisfies clients that expect a key; the gateway does not validate
or forward it. Select `copilot` to use Copilot. Do not configure temperature,
token limits, tools, or structured output: those options are rejected explicitly.
For older Spring AI versions, follow their documented base-URL/path conventions
and clear any default temperature; they are not covered by this acceptance suite.

For prompt cancellation of an established SSE stream with Spring AI 2.0.2, import the included
[`GatewayHttpConfiguration`](examples/spring-ai/src/main/java/io/harnessgateway/GatewayHttpConfiguration.java)
into your Boot application (`@Import(GatewayHttpConfiguration.class)`). Its
`OpenAiHttpClientBuilderCustomizer` aborts the underlying HTTP call before closing
an SSE body. The default Spring AI transport can otherwise block disposal of an
idle stream until another chunk or the gateway timeout arrives. The acceptance
suite includes this configuration and checks cancellation before that timeout.

A standalone client can be constructed as follows:

```java
var model = OpenAiChatModel.builder()
    .options(OpenAiChatOptions.builder()
        .baseUrl("http://127.0.0.1:8789/v1")
        .apiKey("local-placeholder")
        .model("codex")
        .temperature(null)
        .maxRetries(0)
        .build())
    .build();
var client = ChatClient.create(model);
String answer = client.prompt().user("Say hello").call().content();
Flux<String> chunks = client.prompt().user("Say hello").stream().content();
```

Run repeatable Spring Boot acceptance from the repository root (Go, Java 27,
and Maven):

```bash
# Failure handling and stress with Go CLI fixtures; no upstream inference.
go run ./tools/acceptance

# Also test real inference using the authenticated local CLIs.
go run ./tools/acceptance -live

# Select discovered native IDs for the additional blocking/streaming override checks.
go run ./tools/acceptance -live --native-models codex/YOUR_CODEX_MODEL,copilot/YOUR_COPILOT_MODEL

# Test a specific installed/prebuilt gateway without rebuilding it.
go run ./tools/acceptance --gateway-binary /absolute/path/to/harness-gateway
go run ./tools/acceptance --gateway-binary /absolute/path/to/harness-gateway -live

# Keep per-run gateway diagnostics even when acceptance succeeds.
go run ./tools/acceptance --output-dir examples/spring-ai/target/acceptance-logs

# Linux: also run five minutes of fixture soak per harness, without inference.
go run ./tools/acceptance --soak=5m --output-dir examples/spring-ai/target/acceptance-logs

# Include explicit native model selection alongside the default aliases.
go run ./tools/acceptance -live -models codex,copilot,codex/gpt-6.1-sol,copilot/gpt-6.1-sol
```

By default, the runner builds the gateway and Go CLI fixtures. With
`--gateway-binary`, it builds only the CLI fixtures and tests the supplied gateway.
It starts owned gateways on OS-assigned loopback ports, checks readiness, runs
Maven, and stops the gateways. Temporary executables are removed on completion
or interruption. Failed or interrupted runs retain gateway logs in a separate
temporary directory and print its path. With `--output-dir`, every run retains
diagnostics in a unique subdirectory of the specified directory, including logs
from gateways started by the Java tests. It does not stop an existing gateway.
Surefire reports are kept under `examples/spring-ai/target/surefire-reports/`.
CI uploads gateway diagnostics and Surefire reports for each Spring AI job.

`GatewayContractTest` exercises the actual Spring AI client against deterministic
CLI fixtures. It verifies per-request native model overrides and all accepted
reasoning levels without changing later requests, Unicode and multiline text,
ordered instructions and conversation roles, completion IDs/finish reasons/token
usage, final-only SSE output, streaming usage on/off, bounded and isolated chat
memory with clear/eviction and streaming, validation before CLI startup, client
timeouts, explicit retry counts, native model discovery, developer messages, and
multipart text content. Wire features unavailable through Spring AI's chat API
use Java's HTTP client in the same test project. These fixtures validate gateway
forwarding; a native model's reasoning support still needs live acceptance.
Large-payload cases send 256 KiB of UTF-8 prompt text, reject a request exceeding
the 1 MiB wire limit without starting a CLI, and decode 3 MiB of assistant text
containing JSON-escaped control characters in both blocking and SSE clients.

To test an already running gateway directly:

```bash
mvn -f examples/spring-ai/pom.xml test

# Override the URL or test only one enabled harness.
mvn -f examples/spring-ai/pom.xml \
  -Dgateway.url=http://127.0.0.1:8789/v1 -Dgateway.models=codex test

# Exercise both aliases and explicit native model selection.
mvn -f examples/spring-ai/pom.xml -Dgateway.models=codex,copilot,codex/gpt-6.1-sol,copilot/gpt-6.1-sol test
```

The tests start a real Spring Boot context with `spring-ai-starter-model-openai`,
load [`application.properties`](examples/spring-ai/src/test/resources/application.properties),
import `GatewayHttpConfiguration`, and use the injected `ChatClient.Builder` and
`OpenAiChatModel` beans. Each harness
is tested through blocking calls, SSE content reconstruction with token usage,
conversation history, a `MessageChatMemoryAdvisor` conversation across two
requests, high reasoning effort, and HTTP 400 propagation for unsupported options.
The reasoning test requires a model that supports `high`; choose compatible
CLI defaults or explicit native IDs when running it. These tests use the CLIs'
authenticated upstream inference and may consume the account's usage allowance.
Live acceptance also tests a namespaced native model for each selected harness
through blocking and streaming requests, overriding the configured alias in the
same Spring AI client and checking response model metadata and text. By default,
it uses a concrete native ID already present in `--models`, otherwise the alphabetically
first concrete ID in that harness's catalog; `auto` routing entries are excluded.
Use `--native-models` to select models
known to be available to your account. Missing catalog IDs and invalid overrides
fail explicitly; the tests do not silently skip or try other models. These native
checks omit reasoning effort so they do not require a reasoning-capable model.
Native CLIs may return text in a single final chunk. Controlled fixture tests
verify incremental delivery before completion; live tests validate the complete
streamed content and usage without requiring a particular number of text chunks.

The separate `GatewayFailureTest` suite runs only through the acceptance runner.
It uses the real HTTP server, adapters, and Spring Boot starter with Go fixture
CLIs to verify blocking 502/504 responses, SSE errors after partial text, stream
cancellation, and HTTP 429 across harnesses. Additional cases cancel during CLI
initialization and silent inference, and send SIGTERM during buffered and
streaming requests (before and after text). Tests check actual child PIDs are
reaped and a subsequent request succeeds, proving the concurrency slot is released.
Model-discovery cases verify that overload spawns no extra CLI and SIGTERM returns
HTTP 503 while stopping the active discovery process. Concurrent Java HTTP clients
share discovery, one cancelled client leaves the others running, and cached lists
remain available during an active Spring AI completion. Cold and warm catalogs
both reject cross-origin GET/HEAD requests before CLI startup.
Additional HTTP regressions cover shared discovery shutdown with concurrent
GET/HEAD clients, real 30-second cache expiry, failed-refresh errors without stale
results, and one shared recovery refresh for concurrent clients.

On Linux, `GatewayStressTest` adds 66 requests per harness, mixing buffered and
streaming success, injected crashes, cancellation, recovery, and ten-client
overload bursts with a concurrency limit of two. It checks all owned CLI
processes exit, rejected requests spawn none, and the gateway's `/proc` descriptor
count stays within a bounded allowance for retained HTTP connections.

`--soak` enables `GatewaySoakTest` on Linux, for 1 second to 1 hour per harness
(plus warmup). Each round sends 18 requests: blocking/streaming success and
crashes, a gateway timeout, model discovery, cancellation, a ten-client overload
burst, and recovery. Every admitted CLI must exit; rejected requests must spawn
none. Completed PID markers are removed between rounds to bound test bookkeeping
and avoid PID-reuse false positives. CI runs 45 seconds per harness; use several
minutes locally for a longer observation window.

The soak uses a separate gateway **test executable** containing the normal server
and adapters plus file-based runtime sampling. Installed/release executables remain
covered by the ordinary acceptance phase. The test executable samples retained
Go heap/objects and goroutines after GC, only when the Java driver requests a
quiescent sample. Java also records gateway RSS, `/proc` file descriptors, live
CLI counts, and its own JVM heap usage in a per-gateway `soak.csv`. JVM heap is
observational; gateway metrics are checked against explicit allowances for HTTP
pools and runtime caches, with additional early/late plateau checks for runs with
at least six samples. CSV rows also count catalog refreshes and cache hits; runs
of at least a minute verify that expired catalogs refresh again. These are
bounded resource-regression checks, not a proof
that every possible memory leak is absent. The distributed gateway gains no
metrics/debug endpoint. Logs, CSV samples, and XML reports are retained in CI
artifacts and when `--output-dir` is supplied locally.

## Release candidate checks

Run the **CLI compatibility canary** workflow against the exact release
candidate before publishing and verify all three OS jobs. Tag validation also
runs the same matrix. On an authenticated Linux or macOS host, run the installed
candidate and use `harness-gateway doctor --protocol --probe codex` and
`harness-gateway doctor --protocol --probe copilot` for live smoke checks.
Windows authenticated inference still requires a separate host.

## Public release verification

After publishing a stable tag, run the repository-owned verifier from the root:

```bash
go run ./tools/releaseverify --version v0.1.15 --revision "$(git rev-parse 'v0.1.15^{commit}')"
```

It installs through the public Go proxy and checksum database with a private
module cache, checks the expected tag commit, compares the tagged Bash script
with the checksum-verified module. On Linux/macOS it also exercises the script's
default version. Go and Bash installations there must have matching module/version
identities and identical executable bytes. Windows verifies the native Go-installed
`.exe` without invoking Bash. Every installed executable runs 24 HTTP smoke tests
against Go CLI fixtures, including bundled docs, model discovery, origin protection, validation,
and blocking/streaming alias and native model requests. No CLI installation,
authentication, provider key, or upstream inference is required.

Install commands run outside the checkout and leave the user's binaries and Bash
configuration alone. The private download cache is cleaned on completion. Binaries,
gateway logs and a `verification.json` receipt are retained in a unique directory
printed on stderr; stdout contains the JSON receipt. Use `--output-dir` to choose
its parent. Go 1.27.3+ is required; Bash is also required on Linux/macOS.

The **Verify public release** workflow runs this check on Linux, macOS, and
Windows after publication, then runs the Spring AI fixture suite against the
public-installed binary on Linux/macOS. Windows Validate CI first runs the same
24 HTTP checks against a privately installed candidate, including paths with spaces.
These Windows checks use CLI fixtures; they do not establish authenticated Windows
inference acceptance. The workflow can also be dispatched manually for an existing
stable tag. Java 27
and Maven are required for that Spring AI step. Reports and diagnostics are retained
as workflow artifacts. Release titles use only the version tag, such as `v0.1.15`.

The [archive workflow](.github/workflows/release-archives.yml) builds and tests
each native archive before producing the `tested-release-assets` artifact.
Stage its archives and `SHA256SUMS` together on the draft. The
[release checklist](CONTRIBUTING.md#qualify-and-publish-a-release) covers
candidate evidence and public archive verification.
This post-publication workflow supplements pre-release Validate CI; it cannot
prevent publication of a bad tag and never moves or rewrites a tag.

## Compatibility and limits

| Feature | MVP behavior |
| --- | --- |
| `GET /v1/models` | Native IDs plus default aliases; per-provider 30-second cache; shared refresh; healthy catalogs remain available when a peer fails |
| `GET /v1/models?discovery=cache` | Aliases and bounded snapshots with provider freshness; uses no CLI slot |
| `POST /v1/chat/completions` | Buffered JSON or SSE with `stream=true` |
| Messages | `system`, `developer`, `user`, `assistant`; final message must be `user` |
| Content | Strings or nonempty arrays of `{ "type": "text", "text": "..." }` |
| Instructions | Initial system/developer messages combined into CLI session instructions |
| History | Prior user/assistant messages encoded as a role-labelled JSON transcript |
| Sessions | A fresh backend session/process for every request; no cross-request state |
| Copilot disk state | Request-owned temporary configuration/state; shared session store disabled; removed after CLI shutdown on success and failure |
| `n` | Omitted, null, or `1` |
| `reasoning_effort` | Forwarded to the CLI; support depends on the selected native model |
| `stream_options.include_usage` | Supported; backend-reported token counts only |
| `stream_options.include_obfuscation` | Omitted, null, or `false`; padding is unsupported |
| Usage | Optional; covers the harness run, including its own instructions/context |
| Limits | 1 MiB request; 16 MiB UTF-8 assistant text before JSON/SSE encoding; bounded concurrency and duration |
| Slow readers | Ten-second socket-write budget for buffered JSON and each SSE write |
| HTTP validation | Oversized bodies return 413, including trailing whitespace; unsupported methods on API endpoints return 405 with `Allow` |
| Local access | Host must be `localhost` or a loopback IP; cross-origin browser completions and model GET/HEAD requests return 403. No auth is required for curl or Spring AI |
| Harness request errors | Explicit JSON-RPC invalid-parameter rejections and Copilot structured upstream HTTP 400 invalid-request errors return sanitized 400 errors; unclassified CLI failures return 502 |
| Cancellation | HTTP disconnect/deadline stops the request-owned CLI process |
| Other request fields | Rejected with HTTP 400 and an OpenAI-style error envelope; known-field case aliases follow the compatibility limit below |
| Responses, embeddings, images, audio, client tool calls | Unsupported |

Request property names in the schema and examples are canonical. The Go JSON
decoder also accepts case-insensitive matches for known fields, including nested
message, stream-option and text-part fields. Different spellings can target the
same field; for scalars such as `model`, the later matching member wins. For
example, `MODEL` can match `model`. This is an accepted compatibility limit: the
closed, case-sensitive OpenAPI schema does not describe these extra spellings.
Clients should use canonical names and avoid duplicate or case-variant members.
Unknown semantic fields remain rejected.

This is an adaptation of coding harnesses, so it does not provide exact model-API
semantics. History is contextual text, not native role-preserving history import.
System/developer instructions must precede conversation messages and remain subject
to the harness's own instructions. No sampling parameters or token budgets are
silently ignored. SSE failures after output starts emit an error envelope and end
the stream without a successful finish chunk or `[DONE]`.

## Architecture

The implementation follows a small hexagonal architecture:

```text
Spring AI / OpenAI clients
          |
internal/adapters/inbound/openai   HTTP, validation, generated wire types, SSE
          |
internal/application              alias routing and concurrency
          |
internal/domain                   Harness completion port and neutral values
          |
internal/adapters/outbound         Codex app-server / official Copilot Go SDK
```

The application and domain packages do not import HTTP, provider SDKs, or process
protocols. Add a harness by implementing `domain.Harness` and registering its
model alias in `cmd/harness-gateway`. CLI-specific conversation adaptation stays outbound.

The gateway starts each harness CLI and version probe in an owned Unix process
group or Windows Job Object in `internal/process`. Foreground Unix cleanup kills
that process group; descendants that create another process group (`setpgid`) or
session (`setsid`) are outside this guarantee. Supported foreground harnesses
must keep their helpers in the owned group. Use the Linux systemd service when
ordinary detached helpers must also be retired: its cgroup cleanup covers those
helpers on service stop, restart, and crash recovery. It does not add cgroup
containment to individual requests while the service remains running. Windows
cleanup covers descendants retained in the owned Job Object. These mechanisms
are cleanup boundaries, not a sandbox against arbitrary same-user processes.
Codex monitors parent exit
while draining stdout so inherited child pipes cannot hide a crash. The Copilot
SDK connects through a private, token-authenticated loopback bridge that checks
protocol headers (8 KiB) and frame
lengths before SDK allocation. Frames allow six times the 16 MiB decoded-text
budget plus 1 MiB of envelope overhead for JSON escaping. This internal connection
does not change the gateway's public API or CLI-managed authentication. The bridge
consumes its transport token before forwarding the SDK handshake to the stdio CLI,
including older installed versions without connection-token authentication.

Copilot also has a **128 MiB per-operation backlog budget**, charged in serialized
frame bytes before reading a payload or allowing SDK allocation. Session events,
including ignored subagent events, remain charged while waiting in either the SDK
or gateway queue. Taking an event for processing releases its charge, so this is
not a cumulative limit on a long stream. One currently processed event can remain
live in addition to the backlog; individual frames still have the 97 MiB bound.
Exhausting the backlog budget stops that CLI operation and reports a backend
failure (an SSE error without `[DONE]` if streaming already started). This limits
queued wire bytes, not exact Go heap or process RSS: decoding, buffers, object
overhead, other requests, and CLI processes also consume memory.

## Develop

Run the contributor checks from the repository root.

```bash
go run ./tools/check
go build ./...
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for individual CI commands and
authenticated acceptance. The OpenAPI check uses the [pinned upstream snapshot](tools/project-openapi/testdata/README.md).

Go tests use fake harnesses and Go subprocess protocol fixtures, with no upstream
calls. Copilot tests cover crashes, startup and session errors, duplicate messages,
usage, cancellation, and cleanup. A local SDK ping detects a lost Copilot connection
without waiting for the inference deadline. The Maven suite is the separate live
Spring AI acceptance gate.

Transport tests accept exactly 16 MiB of UTF-8 text, reject an additional byte in
both response modes, and verify subsequent requests recover. Real TCP tests keep
clients connected without consuming the response body and check the ten-second
write budget releases both buffered and streaming handlers and backend capacity.
Copilot regressions check descendant cleanup on success, cancellation, crashes,
and model-discovery failures; reject oversized frame headers before SDK allocation;
and exercise partial-frame cancellation and bridge authentication/recovery.

The command routes standard-log library diagnostics through the configured logger.
The SDK's known already-closed TCP writer diagnostic is classified as debug;
unexpected diagnostics remain visible as errors. Spring AI acceptance checks JSON
log records through normal, streaming, and failed Copilot requests.

### Performance measurements

Use the [live throughput benchmark](tools/benchmark/README.md) to compare Codex
and Copilot through HTTP/SSE and directly through their provider adapters.
It records provider-reported end-to-end output TPS, first-text latency, duration,
and raw per-request evidence. Authenticated runs consume account allowance;
ordinary Go tests and the synthetic transport benchmark do not.
Recorded measurements and their qualification limits are in
[performance results](docs/performance/README.md).

### CLI launcher tests

Source builds support native Windows executables, npm `.cmd`/`.bat` entry points,
and `.js` entry points using Node.js. Batch wrappers remain inside the gateway's
Windows Job Object, so cancellation also terminates their native/Node children.
Prompts and model parameters travel over stdin rather than the shell command line.

Windows CI runs the backend and version-probe suites directly and again through
both `.cmd` and `.bat` wrappers. The fixtures cover discovery, buffered/SSE HTTP
responses, failures, cancellation, descendant cleanup, and paths containing spaces,
Unicode, percent signs, exclamation marks, and other shell metacharacters.
A separate CI matrix installs pinned public Codex/Copilot npm packages on Linux,
macOS, and Windows into private directories whose paths contain spaces. It tests
their real entry points, version output, and protocol handshakes without account
credentials or upstream inference. Real Copilot storage tests use an offline local
mock provider and a private CLI profile to verify session-state isolation on
success, cancellation, and process termination. Fixture tests check that the
gateway removes its state directories after failures, including failed creation,
stalled detach, deadline expiry, and response-write errors.
Authenticated inference remains a separate live
acceptance gate; Windows inference has not been qualified.
Real-package version diagnostics allow 20 seconds for cold CLI initialization.
The startup panel keeps its two-second budget and may report `unavailable` for a
slow cold start; the smoke test also checks that bounded fallback.

To run the installed-package smoke tests locally with existing CLIs:

```bash
HARNESS_GATEWAY_TEST_INSTALLED_CLIS=1 go test -v -count=1 -run '^TestInstalledCLI' ./cmd/harness-gateway ./internal/adapters/outbound/codex ./internal/adapters/outbound/copilot
```

Ordinary `go test ./...` skips these real-package tests. The JavaScript launcher
test uses Node.js when available; it skips when Node.js is absent.

The separate **CLI compatibility canary** workflow runs daily at 06:17 UTC and
can be started manually with `workflow_dispatch`. It installs the public npm
`@latest` releases and runs the same installed-package checks on Linux, macOS,
and Windows. Each run retains resolved package versions and Go test output for
14 days. Canary failures are reported separately from the pinned validation
matrix; they do not silently update the validated versions. Scheduled runs use
GitHub's default branch and may start later than the scheduled time.

Copilot state directories are private to individual requests and removed after
the owned CLI stops, including when session deletion cannot complete. This does
not erase the user's CLI profile or prevent the CLI's own operational logs.
An abrupt gateway/host termination can leave temporary directories for normal OS
temporary-file cleanup; graceful request cancellation and shutdown are covered.

Versioned Go-install tests run outside the checkout on Linux, macOS, and Windows
using an isolated local module proxy and private installation/module-cache
directories. They check the installed command's module provenance without
requiring harness CLIs. Bash-install tests run separately on Unix. Spring AI
acceptance remains a Unix suite and can target a supplied executable with
`--gateway-binary`; fixture and live phases both use that exact executable.

GitHub Actions runs formatting, OpenAPI validation, generated-type reproducibility,
vet, tests, and builds on Linux, macOS, and Windows using the latest Go 1.27 patch.
Linux also runs the race detector and pinned `govulncheck` against reachable
vulnerabilities. Race packages run sequentially to bound large-fixture CPU and
memory peaks. Spring Boot acceptance runs on Linux and macOS with Java 27 and
Go CLI fixtures; the `/proc` descriptor stress checks run only on Linux.
The Spring suite uses a gateway installed into a private directory. CI jobs have
explicit execution timeouts, and newer pushes cancel superseded runs for the same
branch/PR. Tag runs are retained. These limits do not shorten GitHub's hosted-runner
queue or eliminate macOS ARM capacity shortages.
An isolated Playwright browser job tests the Scalar interface against the same
Go CLI fixtures. It checks model discovery, buffered and streamed responses,
output before stream completion, cancellation and actual CLI process cleanup,
capacity recovery, error display, custom ports, mobile rendering, and absence of
off-origin requests from Scalar. A separate browser origin verifies no-CORS Blob
POSTs and model GET/HEAD requests return 403 without starting a CLI, including
when the model catalog is already cached. These tests need no logged-in harnesses. Reports, gateway
logs, and screenshots are uploaded as the `scalar-browser-acceptance` artifact.
Authenticated live acceptance remains a local gate, separate from CI.

Run the browser acceptance suite locally with Node.js 26+:

```bash
npm --prefix tools/browser ci --ignore-scripts
cd tools/browser
npx playwright install --only-shell chromium
npm test
```

Artifacts are written to `tools/browser/artifacts/`. Set
`HARNESS_GATEWAY_BROWSER_OUTPUT_DIR` to choose another directory, or
`HARNESS_GATEWAY_BROWSER_EXECUTABLE` to use an existing Chrome/Chromium executable.
Node.js and Playwright are development dependencies only; the gateway and its
embedded documentation do not require them at runtime.
On Linux hosts missing browser libraries, run `npx playwright install-deps chromium`.
CI uses the hosted Ubuntu runner's existing libraries and downloads the pinned
headless shell, with bounded installation and test durations.

API wire types are generated with pinned `oapi-codegen` from
[`api/openapi.json`](api/openapi.json), a narrowed projection of the
[official OpenAI OpenAPI specification](https://github.com/openai/openai-openapi).
Regenerate with `go generate ./api`; never edit `types.gen.go` manually.
The projection records the upstream commit and SHA-256. To reproduce the projection,
download the pinned `sourceURL` in `tools/project-openapi/main.go`, then run:

```bash
go run ./tools/project-openapi -input /path/to/downloaded/openapi.json
go generate ./api
```

The projection also defines the gateway's supported operations, constraints,
and runnable examples. Tests verify that the published document matches this
contract, references resolve locally, and all four completion examples pass
through the real HTTP handler. The pinned Scalar asset's checksum, license,
and update procedure are recorded in
[`docs/assets/README.md`](internal/adapters/inbound/openai/docs/assets/README.md).

Provider integration references:
[Codex App Server](https://learn.chatgpt.com/docs/app-server),
[Copilot Go SDK](https://github.com/microsoft/copilot-sdk/tree/main/go),
[Spring AI OpenAI](https://docs.spring.io/spring-ai/reference/api/chat/openai-chat.html).

## License

Harness-Gateway is licensed under the [Apache License, Version 2.0](LICENSE).
The upstream OpenAI specification's MIT license is retained in
[`api/LICENSE.openai`](api/LICENSE.openai).
The bundled Scalar API Reference is MIT licensed; its license is retained in
[`LICENSE.scalar`](internal/adapters/inbound/openai/docs/assets/LICENSE.scalar)
and is available from the running gateway at `/docs/assets/LICENSE.scalar`.
