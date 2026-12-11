# Contributing to Harness-Gateway

For everyday Go edits, run these commands from the repository root with Go
1.27.3 or later.

```sh
go run ./tools/check --quick
go run ./tools/check --quick ./internal/application
```

Quick mode checks formatting across the repository and runs vet and tests for
the gateway and internal packages by default. Supply package patterns to focus
vet and tests on the packages you changed.

Run the full CI-equivalent Go check and build before submitting changes.

```sh
go run ./tools/check
go build ./...
```

The check reports formatting, vet, tests, OpenAPI validation, projection drift
against the checked-in upstream snapshot, and generated Go type drift. It
runs on Linux, macOS, and Windows with no CLI login, Node.js, or Java. A cold Go
module cache needs the usual module downloads. Use `go fmt ./...` to fix
formatting and `go generate ./api` after intentional schema changes. The
[snapshot instructions](tools/project-openapi/testdata/README.md) cover updating
the upstream input.

## Reproduce the CI checks

| Check | Local command |
| --- | --- |
| Race detector (Linux) | `go test -race -p 1 ./...` |
| Go vulnerability scan | `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...` |
| CLI and process lifecycle | `go test -count=1 ./cmd/harness-gateway ./internal/process ./internal/adapters/outbound/...` |
| Windows launchers | Repeat the lifecycle command with `HARNESS_GATEWAY_TEST_CLI_WRAPPER` set to `.cmd` and `.bat`. Run `go test -count=5 -timeout=3m ./internal/process` for repeated native launcher coverage. |
| Browser (Node.js 26+) | In `tools/browser`, run `npm ci --ignore-scripts`, `npx playwright install --only-shell chromium`, then `npm test`. Inspect the screenshots and gateway log in `tools/browser/artifacts` or set `HARNESS_GATEWAY_BROWSER_OUTPUT_DIR`. |
| Spring AI (Java 27 and Maven, Unix) | `go run ./tools/acceptance --output-dir examples/spring-ai/target/acceptance-logs --soak=45s`. Use `--soak=0s` on macOS, or point `--gateway-binary` at a privately installed binary. Inspect the gateway logs and `examples/spring-ai/target/surefire-reports`. |
| Systemd lifecycle | Run [Validate's systemd job](.github/workflows/validate.yml) on a disposable Ubuntu runner. Its script creates a disposable account, installs the previous release and the candidate, and captures service output and the user journal. |
| Installed Windows binary | Set `GOBIN` to a private absolute path and run `go install ./cmd/harness-gateway`. Set `HARNESS_GATEWAY_TEST_INSTALLED_GATEWAY=1`, `HARNESS_GATEWAY_INSTALLED_GATEWAY` to its full path, and `HARNESS_GATEWAY_EXPECT_REVISION` to `git rev-parse HEAD`. Run `go test -v -count=1 -timeout=3m -run '^TestInstalledGatewaySmoke$' ./tools/releaseverify`. |

For installed launchers, install the packages from the
[CI-tested version file](.github/tested-cli-versions.env) into a private npm
prefix on PATH. Set `HARNESS_GATEWAY_TEST_INSTALLED_CLIS=1` and the two expected
version variables from that file, then run

```sh
go test -v -count=1 -timeout=3m -run '^TestInstalledCLI' ./cmd/harness-gateway ./internal/adapters/outbound/codex ./internal/adapters/outbound/copilot
```

To reproduce the latest-CLI canary, install both packages with `@latest` and
leave the expected version variables unset. The test log reports the resolved
versions. To reproduce a Linux framing fuzz failure, rerun the failing target
from [Validate](.github/workflows/validate.yml) with its retained corpus.

Authenticated acceptance is opt-in. On Linux, log in to both CLIs as described
in the [quickstart](README.md#quickstart) and add `--live` to the Spring AI
acceptance command. Use `--native-models codex/ID,copilot/ID` to pin known
models. For a single running gateway, use `harness-gateway doctor --probe MODEL`
with its listen address and harness configuration. Both paths use account
allowance. Authenticated inference on Windows remains unqualified.

## Python SDK acceptance

On Linux, use Python 3.13 and the [pinned SDK](examples/python-openai/requirements.txt)
in a virtual environment. Run this from the repository root with the environment
activated.

```sh
HARNESS_GATEWAY_PYTHON_SDK="$(command -v python)" go test -v -count=1 -timeout=3m -run '^TestPythonSDK$' ./tools/releaseverify
```

The test builds and launches the CLI fixtures on loopback. It exercises the
documented example and checks post-error recovery and cancellation without using
provider accounts.

## Qualify and publish a release

1. Prepare the version in the gateway build identity, installer default, OpenAPI
   projection, examples, and release notes. Run the full Validate workflow and
   the [archive workflow](.github/workflows/release-archives.yml) on the candidate
   commit. Push the candidate to `dev` to run both workflows before tagging.
   Open a pull request from `dev` to `main` when the candidate is ready.
2. On Linux, extract the candidate archive and verify its checksum. Start the
   extracted binary with the CI-tested CLIs and capture one authenticated
   streamed reply from each provider. Record the gateway commit, CLI versions,
   and selected models. This consumes account allowance. Keep the fixture and
   authenticated results separate.
3. Use the pull request for review and CI. After its checks pass, verify that
   the current `main` is an ancestor of the reviewed `dev` commit. Fast-forward
   `main` with `git push origin <qualified-dev-sha>:refs/heads/main`, then tag
   that same commit. Wait for Validate, the CLI canary, and
   the archive matrix for that tag. Download `tested-release-assets` from the
   successful tag run. Create a draft release whose title equals the tag and
   attach those five archives and `SHA256SUMS`. Compare the staged downloads
   against the manifest from that run, retaining the run URL as release evidence.
4. Publish the draft and monitor **Verify public release**. It checks the public
   assets, tagged Go and Bash installs, and existing fixture behavior. Compare
   the public `SHA256SUMS` to the artifact from the candidate run. If verification
   fails, pause promotion and record the affected asset. Changes to source or
   binary bytes require a corrective version.
