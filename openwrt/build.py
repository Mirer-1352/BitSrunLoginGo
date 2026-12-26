"""Build a three-file overlay for an existing ImmortalWrt LuCI installation."""

import argparse
import gzip
import hashlib
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile


HERE = Path(__file__).resolve().parent
TARGETS = {
    "x86_64": {"GOARCH": "amd64", "GOAMD64": "v1"},
    "aarch64": {"GOARCH": "arm64", "GOARM64": "v8.0"},
    "mipsel": {"GOARCH": "mipsle", "GOMIPS": "softfloat"},
    "mips": {"GOARCH": "mips", "GOMIPS": "softfloat"},
}
FILES = {
    "usr/bin/bitsrunlogin-go": 0o755,
    "etc/init.d/bitsrunlogin-go": 0o755,
    "www/luci-static/resources/view/bitsrunlogin-go/config.js": 0o644,
}


def compile_binary(target_env, destination):
    env = dict(os.environ, GOOS="linux", CGO_ENABLED="0", **target_env)
    subprocess.run(
        ["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
         "-ldflags", "-s -w", "-o", str(destination.resolve()), "./cmd/bitsrun"],
        check=True, cwd=HERE.parent, env=env,
    )


def build(target, destination):
    output = destination / ("bitsrunlogin-go-" + target + ".tar.gz")
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "bitsrunlogin-go"
        compile_binary(TARGETS[target], binary)
        sources = {name: HERE / "files" / name for name in FILES}
        sources["usr/bin/bitsrunlogin-go"] = binary
        with output.open("wb") as raw, gzip.GzipFile(filename="", fileobj=raw, mode="wb", mtime=0) as gz, \
                tarfile.open(fileobj=gz, mode="w", format=tarfile.USTAR_FORMAT) as archive:
            for name, source in sources.items():
                info = tarfile.TarInfo(name)
                info.size = source.stat().st_size
                info.mode = FILES[name]
                with source.open("rb") as stream:
                    archive.addfile(info, stream)
        with tarfile.open(output) as archive:
            if archive.getnames() != list(FILES):
                raise ValueError("Unexpected archive layout")
            for member in archive:
                data = archive.extractfile(member).read()
                if data != sources[member.name].read_bytes() or member.mode != FILES[member.name]:
                    raise ValueError("Content or permission mismatch for " + member.name)
                if member.name.startswith("etc/") and b"\r" in data:
                    raise ValueError("Init script must use LF line endings")
    print(hashlib.sha256(output.read_bytes()).hexdigest(), " " + output.name, flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("targets", nargs="+", choices=TARGETS)
    parser.add_argument("--out", type=Path, default=HERE.parent / "build" / "openwrt")
    args = parser.parse_args()
    args.out.mkdir(parents=True, exist_ok=True)
    for target in args.targets:
        build(target, args.out)


if __name__ == "__main__":
    main()
