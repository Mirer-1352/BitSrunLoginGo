"""Build local OpenWrt opkg packages with the Go toolchain and Python 3.8+."""

import argparse
import gzip
import hashlib
import io
from pathlib import Path
import re
import tarfile
import tempfile

from build import HERE, TARGETS, compile_binary


CORE = "bitsrunlogin-go"
APP = "luci-app-bitsrunlogin-go"
FULL = APP + "-full"
VERSION = "1.6.8-r20261226"
# Use the YY.DDD sequence used by LuCI, so installed 24.x/25.x builds upgrade.
APP_VERSION = "26.360.1-r1"
URL = "https://github.com/Mirer-1352/BitSrunLoginGo"
BINARY = "usr/bin/" + CORE
CONFIG = "etc/config/" + CORE
INIT = "etc/init.d/" + CORE
VIEW = "www/luci-static/resources/view/" + CORE + "/"
APP_FILES = (
    "usr/share/luci/menu.d/" + APP + ".json",
    "usr/share/rpcd/acl.d/" + APP + ".json",
    VIEW + "config.js",
    VIEW + "log.js",
)
CORE_DEPS = ("ca-bundle", "jshn", "uci", "procd")
LUCI_DEPS = ("luci-base", "rpcd-mod-file")
DEFAULT_ARCHES = (
    "x86_64", "aarch64_generic", "aarch64_cortex-a53", "aarch64_cortex-a55",
    "aarch64_cortex-a72", "aarch64_cortex-a76", "arm_cortex-a7_neon-vfpv4",
    "arm_cortex-a9_vfpv3-d16", "arm_cortex-a15_neon-vfpv4",
    "mipsel_24kc", "mipsel_74kc", "mips_24kc",
)


def target_for(arch):
    """The outer architecture must match an actual opkg architecture, never 'all'."""
    if not re.fullmatch(r"[a-z0-9_][a-z0-9_.+-]{1,63}", arch):
        raise ValueError("Invalid opkg architecture: " + arch)
    if arch == "x86_64":
        return TARGETS["x86_64"]
    for family in ("aarch64", "mipsel", "mips"):
        if arch.startswith(family + "_"):
            return TARGETS[family]
    if arch.startswith("arm_cortex-a"):
        return {"GOARCH": "arm", "GOARM": "7,softfloat"}
    if arch.startswith(("arm_arm926", "arm_arm1176", "arm_xscale", "arm_mpcore")):
        return {"GOARCH": "arm", "GOARM": "5,softfloat"}
    if arch.startswith("i386_"):
        return {"GOARCH": "386", "GO386": "softfloat"}
    raise ValueError("Unsupported architecture, use the exact opkg name: " + arch)


def pack(entries, data=False):
    """Write paths relative to ./ as expected by OpenWrt's tar-based ipkg format."""
    result = io.BytesIO()
    with gzip.GzipFile(filename="", fileobj=result, mode="wb", mtime=0, compresslevel=6) as gz, \
            tarfile.open(fileobj=gz, mode="w", format=tarfile.GNU_FORMAT) as tar:
        if data:
            parents = {p.as_posix() for name in entries for p in Path(name).parents if p != Path(".")}
            for parent in sorted(parents):
                info = tarfile.TarInfo("./" + parent + "/")
                info.type = tarfile.DIRTYPE
                info.mode = 0o755
                tar.addfile(info)
        for path, (content, mode) in entries.items():
            info = tarfile.TarInfo("./" + path)
            info.size = len(content)
            info.mode = mode
            tar.addfile(info, io.BytesIO(content))
    return result.getvalue()


def read_files(paths):
    files = {}
    for name in paths:
        data = (HERE / "files" / name).read_bytes()
        if b"\r" in data:
            raise ValueError("Use LF in " + name)
        files[name] = (data, {CONFIG: 0o600, INIT: 0o755}.get(name, 0o644))
    return files


def hook(action):
    return ('#!/bin/sh\n'
            '[ -s "$IPKG_INSTROOT/lib/functions.sh" ] || exit 0\n'
            '. "$IPKG_INSTROOT/lib/functions.sh"\n'
            'default_' + action + ' "$0" "$@"\n').encode()


def build_ipk(directory, name, version, arch, files, depends, description, conflicts=()):
    has_luci = name in (APP, FULL)
    data = pack(files, data=True)
    licenses = []
    if BINARY in files:
        licenses.append("AGPL-3.0-only")
    licenses.append("GPL-3.0-only")
    fields = [
        "Package: " + name,
        "Version: " + version,
        "Depends: " + ", ".join(depends),
        "Section: " + ("luci" if has_luci else "net"),
        "Architecture: " + arch,
        "Maintainer: Mirer-1352",
        "Source: " + URL,
        "License: " + " ".join(licenses),
        "URL: " + URL,
        "Installed-Size: " + str(len(gzip.decompress(data))),
    ]
    if conflicts:
        fields.append("Conflicts: " + ", ".join(conflicts))
    fields.append("Description: " + description)
    control = {
        "control": (("\n".join(fields) + "\n").encode(), 0o644),
        "postinst": (hook("postinst"), 0o755),
        "prerm": (hook("prerm"), 0o755),
    }
    if CONFIG in files:
        control["conffiles"] = (("/" + CONFIG + "\n").encode(), 0o644)
    if has_luci:
        control["postrm"] = (b'#!/bin/sh\n[ -n "$IPKG_INSTROOT" ] || rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*\nexit 0\n', 0o755)
    payload = pack({
        "debian-binary": (b"2.0\n", 0o644),
        "data.tar.gz": (data, 0o644),
        "control.tar.gz": (pack(control), 0o644),
    })
    output = directory / f"{name}_{version}_{arch}.ipk"
    output.write_bytes(payload)
    return output


def build_packages(directory, arches, layout="both"):
    split = directory / "split" if layout == "both" else directory
    full = directory / "full" if layout == "both" else directory
    groups = {}
    for arch in dict.fromkeys(arches):
        groups.setdefault(tuple(target_for(arch).items()), []).append(arch)
    app = read_files(APP_FILES)
    common = read_files((INIT, CONFIG))
    if layout in ("full", "both"):
        full.mkdir(parents=True, exist_ok=True)
    if layout in ("split", "both"):
        split.mkdir(parents=True, exist_ok=True)
        yield build_ipk(split, APP, APP_VERSION, "all", app,
                        LUCI_DEPS + (CORE + " (>= " + VERSION + ")",),
                        "LuCI settings and log viewer for BitSrunLogin-Go.", (FULL,))
    with tempfile.TemporaryDirectory() as temp:
        binary = Path(temp) / CORE
        for target, compatible in groups.items():
            compile_binary(dict(target), binary)
            core = {**common, BINARY: (binary.read_bytes(), 0o755)}
            for arch in compatible:
                if layout in ("split", "both"):
                    yield build_ipk(split, CORE, VERSION, arch, core, CORE_DEPS,
                                    "Srun login with independent link probes and recovery timers.", (FULL,))
                if layout in ("full", "both"):
                    yield build_ipk(full, FULL, VERSION, arch, {**core, **app},
                                    CORE_DEPS + LUCI_DEPS, "BitSrunLogin-Go daemon and LuCI application.",
                                    (CORE, APP))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("arches", nargs="*", default=DEFAULT_ARCHES,
                        help="Exact opkg print-architecture names, e.g. aarch64_cortex-a53")
    parser.add_argument("--out", type=Path, default=HERE.parent / "build" / "ipk")
    parser.add_argument("--layout", choices=("both", "split", "full"), default="both")
    args = parser.parse_args()
    lines = []
    for package in build_packages(args.out, args.arches, args.layout):
        line = hashlib.sha256(package.read_bytes()).hexdigest() + "  " + package.relative_to(args.out).as_posix()
        print(line, flush=True)
        lines.append(line)
    (args.out / "SHA256SUMS").write_bytes(("\n".join(sorted(lines)) + "\n").encode("ascii"))


if __name__ == "__main__":
    main()
