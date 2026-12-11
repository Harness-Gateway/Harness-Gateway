# Live throughput benchmark

Run from the repository root after logging in to both CLIs:

```bash
go run ./tools/benchmark -live \
  -model gpt-6.1-sol -reasoning-effort low \
  -samples 10 -warmups 1 \
  -output-dir /tmp/harness-gateway-benchmark-results
```

The output directory must not exist. `-live` explicitly enables authenticated
inference and consumes account allowance. Choose a native model supported by both
accounts. The fixed synthetic prompt requests forty short numbered Go explanations;
no repository data is submitted. CLIs use the same temporary empty working directory
for both routes, with the production adapters' read-only/disabled-tool policies.
Existing authentication is used; the installed gateway service is not changed.

Each provider gets one excluded warmup and ten measured requests on each path:

- `direct`: call the production provider adapter, including its ephemeral CLI
  process, session setup, protocol, usage collection and cleanup.
- `http`: the production application and OpenAI HTTP handler, served on an
  ephemeral numeric loopback TCP port, consumed by an SSE client with usage enabled.

This baseline bypasses application/HTTP handling while preserving CLI protocol
and session policy. It does not invoke interactive CLI mode, `codex exec`, or
`copilot -p`. HTTP runs in the benchmark process; this is a source implementation
measurement, rather than an installed executable/service or remote-network test.

All requests run sequentially at concurrency one. Provider order is interleaved;
direct/HTTP order is reversed every round to reduce ordering bias. Every completion
starts a fresh CLI process, even after warmups. Warmups can warm OS/provider caches,
but there is no reused CLI session. Provider prompt caching is not controlled.
Built-in CLI retries may occur; the runner does not retry failed samples.

## Mixed-provider load against an installed gateway

Start the installed gateway on numeric loopback. Run the same workload with
`-parallel 1`, `-parallel 2` and `-parallel 4`, using a new output directory
each time. Keep gateway capacity fixed to observe overload, or match it to
each setting to compare scaling.

```bash
go run ./tools/benchmark -live -installed-url http://127.0.0.1:8789 \
  -parallel 4 -samples 10 -output-dir /tmp/harness-gateway-installed-4
```

This mode alternates providers in batches and records every response, including
429s and failures. Observed aggregate TPS divides reported output tokens by
measured batch wall time. On Linux, pass `-installed-pid PID` to sample gateway
and combined descendant RSS every 100 ms. Short-lived processes can be missed,
and combined RSS can count shared pages more than once.

For phase timing, run a separate installed gateway with `--phase-timing
--log-format json` and redirect stderr to a fresh per-invocation file. Pass that
file with `-phase-log`. The benchmark joins completion phase durations to its
HTTP request IDs and writes `phases.json` with the gateway build, reported CLI
versions, per-request durations in nanoseconds, and distributions in seconds.
The phase clocks measure process launch through CLI handshake, session creation,
submission to the first nonempty text, and request-owned cleanup. For Copilot,
submission includes scheduling the send goroutine. Rejected requests start no
backend phases. Failed or canceled requests may report only the phases reached.

```bash
go build -o /tmp/hg-benchmark ./tools/benchmark
work=$(mktemp -d)
launch=$(date -u +%Y-%m-%dT%H:%M:%S.%NZ)
harness-gateway --listen 127.0.0.1:8790 --directory "$work" --concurrency 2 \
  --phase-timing --log-format json 2>"$work/gateway.jsonl" &
gateway_pid=$!
trap 'kill "$gateway_pid" 2>/dev/null; wait "$gateway_pid" 2>/dev/null' EXIT
/tmp/hg-benchmark -live -installed-url http://127.0.0.1:8790 \
  -installed-launch-time "$launch" -installed-pid "$gateway_pid" \
  -phase-log "$work/gateway.jsonl" -model gpt-6.1-sol -reasoning-effort low \
  -parallel 4 -samples 10 -output-dir "$work/results"
```

This Linux example timestamps a new process just before launch and polls
`/health` every 10 ms until it succeeds. `launch_to_health_observed_seconds`
includes the time until the benchmark can observe the listener. Avoid building
the benchmark between launch and measurement. When targeting a gateway that
is already running, omit `-installed-launch-time`. `health_probe_seconds`
records the wait for a successful health probe when phase logging or a launch
timestamp is supplied.

For a capacity comparison, restart the gateway for each run. First hold capacity
at 2 and offer 1, 2, and 4 concurrent requests. Then set capacity to each offered
concurrency. Keep the executable, CLI versions, native model, fixed prompt,
sample count, and reasoning setting constant. Vary reasoning effort in a
separate run at a fixed capacity and load. Compare first-text median and p95
alongside TPS, successful requests, HTTP 429s, other failures, and gateway and
combined CLI descendant peak RSS.

## Metrics and evidence

`samples.jsonl` retains every request, including warmups, with timestamps, total
wall duration, first/last nonempty assistant-text arrival, provider usage, finish
reason, text bytes/chunk count and a text SHA-256. The fixed prompt is identified
by SHA-256 in `metadata.json`. The direct/HTTP runner writes `gateway.log` and
records CLI and build provenance in `metadata.json`. Installed runs with phase
logging record this provenance in `phases.json`. The direct/HTTP runner updates
`summary.json` after every completed sample, and installed runs write it after
the workload. `result.json` records the run outcome. Failed requests stop the
direct/HTTP comparison. Installed mode records the full batch, and failed
requests never contribute tokens.

End-to-end TPS is **provider-reported output tokens / full request seconds**.
Duration includes CLI startup, inference, and cleanup through direct completion
return or receipt of SSE `[DONE]`. First-text timing ignores role-only SSE chunks.
Missing text, stream errors, non-success finishes, and truncated streams fail the measurement. Successful requests without positive output usage contribute latency and are counted in `missing_positive_output_usage`. No token counts are inferred from
bytes, words, or SSE chunk counts.

Provider output usage may include reasoning tokens. The gateway's usage structure
does not distinguish those from visible text, so this is not pure visible-token
decoding TPS. Provider-owned system prompts/context and accounting can differ even
for the same native model name. Compare each provider's two paths before drawing
cross-provider conclusions.

Summaries report per-request median/min/max and nearest-rank p95. Per-group
aggregate TPS divides output tokens by successful measured request time.
Installed aggregate TPS divides output tokens by measured batch wall time. Both
exclude warmups and between-batch gaps. With ten samples, nearest-rank p95 is the maximum;
it is descriptive and does not establish a reliable production tail bound.
Remote service variability prevents a small live direct/HTTP difference from
establishing gateway overhead or statistical equivalence.

## Isolating local transport overhead

The synthetic benchmark replaces the CLI with 32 fixed text chunks and known
usage. It exercises the production application, HTTP handler, SSE client, and
measurement bookkeeping, isolating local work from remote inference variance:

```bash
go test ./tools/benchmark -run '^$' -bench '^BenchmarkTransport$' \
  -benchmem -count 5 -benchtime 1s
```

This reports mean nanoseconds per operation and allocations for each repetition,
not live model TPS or per-request p95. It is an in-process loopback measurement;
installed service scheduling, disk logging, larger responses, concurrent traffic,
and different client/network stacks require separate measurements.
