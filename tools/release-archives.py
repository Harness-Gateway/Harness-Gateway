"""Build and smoke-test a native release archive, or check its release manifest."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import tarfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
PLATFORMS = {
    ("linux", "amd64"),
    ("linux", "arm64"),
    ("darwin", "amd64"),
    ("darwin", "arm64"),
    ("windows", "amd64"),
}
VERSION = r"v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)"


def run(*args, **kwargs):
    return subprocess.run(args, cwd=ROOT, check=True, text=True, **kwargs)


def archive_name(version, platform):
    system, arch = platform
    extension = "zip" if system == "windows" else "tar.gz"
    return f"harness-gateway_{version}_{system}_{arch}.{extension}"


def pack(output, version):
    env = json.loads(run("go", "env", "-json", "GOOS", "GOARCH", "GOHOSTOS", "GOHOSTARCH",
                         capture_output=True).stdout)
    platform = env["GOOS"], env["GOARCH"]
    if platform not in PLATFORMS or platform != (env["GOHOSTOS"], env["GOHOSTARCH"]):
        raise ValueError(f"release packaging requires a supported native runner, got {platform}")
    revision = run("git", "rev-parse", "HEAD", capture_output=True).stdout.strip()
    executable = "harness-gateway.exe" if platform[0] == "windows" else "harness-gateway"
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="harness-gateway-release-") as directory:
        root = Path(directory)
        binary = root / executable
        run("go", "build", "-buildvcs=true", "-trimpath", "-o", str(binary),
            "./cmd/harness-gateway")
        identity = run(str(binary), "--version", capture_output=True).stdout.strip()
        pattern = rf"Harness-Gateway ({VERSION}) \({revision}; {platform[0]}/{platform[1]}\)"
        match = re.fullmatch(pattern, identity)
        if not match or (version is not None and version != match[1]):
            raise ValueError(f"binary does not match the clean candidate revision and version: {identity}")

        archive = root / archive_name(match[1], platform)
        extracted = root / "Extracted gateway"
        extracted.mkdir()
        sources = [binary, ROOT / "LICENSE"]
        if platform[0] == "windows":
            with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as package:
                for source in sources:
                    package.write(source, source.name)
            with zipfile.ZipFile(archive) as package:
                package.extractall(extracted)
        else:
            with tarfile.open(archive, "w:gz") as package:
                for source in sources:
                    package.add(source, arcname=source.name)
            with tarfile.open(archive) as package:
                package.extractall(extracted, filter="data")

        fixture_env = dict(os.environ, HARNESS_GATEWAY_TEST_INSTALLED_GATEWAY="1",
                           HARNESS_GATEWAY_INSTALLED_GATEWAY=str(extracted / executable),
                           HARNESS_GATEWAY_EXPECT_REVISION=revision)
        run("go", "test", "-v", "-count=1", "-timeout=3m", "-run", "^TestInstalledGatewaySmoke$",
            "./tools/releaseverify", env=fixture_env)
        published = output / archive.name
        with archive.open("rb") as source, published.open("xb") as target:
            for chunk in iter(lambda: source.read(1024 * 1024), b""):
                target.write(chunk)
        print(f"{published.name} tested at {revision}")


def checksum_contents(directory, version):
    paths = sorted(path for path in directory.iterdir() if path.name != "SHA256SUMS")
    if version is None and paths:
        match = re.match(rf"harness-gateway_({VERSION})_", paths[0].name)
        version = match[1] if match else None
    if version is None or not re.fullmatch(VERSION, version):
        raise ValueError("could not identify the release version")
    names = sorted(archive_name(version, platform) for platform in PLATFORMS)
    if [path.name for path in paths] != names:
        raise ValueError(f"expected exactly these release archives: {', '.join(names)}")
    lines = []
    for path in paths:
        with path.open("rb") as source:
            digest = hashlib.file_digest(source, "sha256").hexdigest()
        lines.append(f"{digest}  {path.name}\n")
    return "".join(lines).encode("ascii")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("pack", "manifest", "verify"))
    parser.add_argument("directory", type=Path)
    parser.add_argument("--version")
    args = parser.parse_args()
    directory = args.directory.resolve()
    try:
        if args.action == "pack":
            pack(directory, args.version)
            return
        expected = checksum_contents(directory, args.version)
        manifest = directory / "SHA256SUMS"
        if args.action == "manifest":
            with manifest.open("xb") as target:
                target.write(expected)
        elif manifest.read_bytes() != expected:
            raise ValueError("release archives differ from SHA256SUMS")
        print(expected.decode("ascii"), end="")
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"release archives: {error}\n")


if __name__ == "__main__":
    main()
