# OpenAI Python SDK example

Start Harness-Gateway with `harness-gateway --harnesses auto`. Select the alias it
reports at startup. The example uses Python 3.13 and the pinned OpenAI SDK.

From this directory, create a virtual environment and run:

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -r requirements.txt
python chat.py --model codex 'Say hello'
```

On Windows PowerShell, use `py -3.13 -m venv .venv` and
`.venv\Scripts\Activate.ps1`. Switch the model to `copilot` for the Copilot CLI,
or pass a specific native ID. Use `--base-url http://127.0.0.1:8790/v1` for a
different local port. Press Ctrl+C to close a running stream.

The SDK uses the placeholder key `local`. Sign-in stays with the CLI.
Retries are disabled so each invocation sends one completion request.
