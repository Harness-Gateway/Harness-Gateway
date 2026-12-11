# Contributing to Harness-Gateway

Run this from the repository root with Go 1.27.3 or later.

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
