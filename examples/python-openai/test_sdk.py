"""Fixture acceptance invoked by the Go release verifier on Linux."""

import os
from pathlib import Path
import selectors
import signal
import subprocess
import sys
import time
import unittest

from openai import DefaultHttpxClient, OpenAI


BASE_URL, COPILOT_PID = sys.argv[1:]
CHAT = Path(__file__).with_name("chat.py")


def command(model, prompt):
    return [sys.executable, str(CHAT), "--base-url", BASE_URL, "--model", model, prompt]


class GatewaySDKTest(unittest.TestCase):
    def test_completion_and_catalog(self):
        with OpenAI(
            base_url=BASE_URL,
            api_key="local",
            timeout=5.0,
            max_retries=0,
            http_client=DefaultHttpxClient(trust_env=False),
        ) as client:
            response = client.models.with_raw_response.list(extra_query={"discovery": "cache"})
            self.assertEqual(
                response.headers["X-Harness-Gateway-Catalog-State"],
                "codex=unavailable, copilot=unavailable",
            )
            self.assertEqual([model.id for model in response.parse()], ["codex", "copilot"])
            self.assertEqual(
                {model.id for model in client.models.list()},
                {"codex", "copilot", "codex/native-one", "codex/native-two",
                 "copilot/native-one", "copilot/native-two"},
            )
            for model in ("codex", "copilot"):
                with self.subTest(model=model):
                    completion = client.chat.completions.create(
                        model=model, messages=[{"role": "user", "content": "normal"}]
                    )
                    self.assertEqual(completion.choices[0].message.content, "hello world")
                    result = subprocess.run(command(model, "normal"), capture_output=True, timeout=10)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertEqual(result.stdout.strip(), b"hello world")

    def test_errors(self):
        missing = subprocess.run(command("missing", "normal"), capture_output=True, timeout=10)
        self.assertEqual(missing.returncode, 1)
        self.assertEqual(missing.stdout, b"")
        self.assertIn(b"model_not_found", missing.stderr)
        self.assertIn(b"request ID", missing.stderr)
        partial = subprocess.run(command("copilot", "aborted-post"), capture_output=True, timeout=10)
        self.assertEqual(partial.returncode, 1, partial.stderr)
        self.assertEqual(partial.stdout, b"partial")
        self.assertIn(b"request ID", partial.stderr)

    def test_interrupt_releases_cli_and_slot(self):
        with subprocess.Popen(command("copilot", "hold"), stdout=subprocess.PIPE,
                              stderr=subprocess.PIPE) as chat:
            try:
                with selectors.DefaultSelector() as selector:
                    selector.register(chat.stdout, selectors.EVENT_READ)
                    self.assertTrue(selector.select(timeout=10), "fixture produced no text")
                    self.assertEqual(os.read(chat.stdout.fileno(), 5), b"ready")
                pid = int(Path(COPILOT_PID).read_text())
                self.assertTrue(Path(f"/proc/{pid}").exists())
                chat.send_signal(signal.SIGINT)
                _, stderr = chat.communicate(timeout=10)
                self.assertEqual(chat.returncode, 130, stderr)
            finally:
                if chat.poll() is None:
                    chat.kill()
                    chat.communicate(timeout=5)

        deadline = time.monotonic() + 5
        while Path(f"/proc/{pid}").exists() and time.monotonic() < deadline:
            time.sleep(0.02)
        self.assertFalse(Path(f"/proc/{pid}").exists(), "canceled fixture still running")
        recovered = subprocess.run(command("copilot", "normal"), capture_output=True, timeout=10)
        self.assertEqual(recovered.returncode, 0, recovered.stderr)
        self.assertEqual(recovered.stdout.strip(), b"hello world")


if __name__ == "__main__":
    unittest.main(argv=[sys.argv[0]], verbosity=2)
