"""Stream a text reply from a local Harness-Gateway."""

import argparse
import sys
from urllib.parse import urlsplit

from openai import APIError, DefaultHttpxClient, OpenAI


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("prompt")
    parser.add_argument("--model", default="codex")
    parser.add_argument("--base-url", default="http://127.0.0.1:8789/v1")
    args = parser.parse_args()
    url = urlsplit(args.base_url)
    if (
        url.scheme != "http"
        or url.hostname not in {"127.0.0.1", "::1", "localhost"}
        or url.username is not None
        or url.password is not None
        or url.path.rstrip("/") != "/v1"
        or url.query
        or url.fragment
    ):
        parser.error("--base-url must be a loopback HTTP URL ending in /v1")

    request_id = None
    finished = False
    try:
        # The SDK requires a value here. The harness CLI provides authentication.
        with OpenAI(
            base_url=args.base_url,
            api_key="local",
            max_retries=0,
            timeout=180.0,
            http_client=DefaultHttpxClient(trust_env=False),
        ) as client:
            with client.chat.completions.with_streaming_response.create(
                model=args.model,
                messages=[{"role": "user", "content": args.prompt}],
                stream=True,
            ) as response:
                request_id = response.headers.get("x-request-id")
                for chunk in response.parse():
                    for choice in chunk.choices:
                        if choice.delta.content:
                            print(choice.delta.content, end="", flush=True)
                        finished = finished or choice.finish_reason is not None
                if not finished:
                    raise RuntimeError("The reply ended before a finish chunk arrived")
        print()
        return 0
    except KeyboardInterrupt:
        print("\nCanceled.", file=sys.stderr)
        return 130
    except (APIError, RuntimeError) as error:
        request_id = request_id or getattr(error, "request_id", None)
        suffix = f" (request ID {request_id})" if request_id else ""
        print(f"\nChat failed: {error}{suffix}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
