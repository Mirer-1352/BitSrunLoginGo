"""Check a local build against its SHA256SUMS, sources, opkg metadata and ELF headers."""

from argparse import ArgumentParser
from email.parser import BytesParser
import gzip
import hashlib
import io
from pathlib import Path
import tarfile

import ipk


def check(ok, message):
    if not ok:
        raise ValueError(message)


def unpack(blob):
    result = {}
    with tarfile.open(fileobj=io.BytesIO(blob), mode="r:gz") as archive:
        for entry in archive:
            check(entry.name.startswith("./") and ".." not in entry.name.split("/"), entry.name)
            check(entry.uid == 0 and entry.gid == 0, "Unexpected owner")
            if entry.isdir():
                continue
            path = entry.name[2:]
            check(entry.isfile() and path not in result and not path.startswith("/"), path)
            result[path] = (archive.extractfile(entry).read(), entry.mode)
    return result


def check_elf(data, arch):
    # EI_CLASS, EI_DATA and e_machine. MIPS variants have opposite byte order.
    expected = {
        "amd64": (2, 1, 62), "386": (1, 1, 3), "arm64": (2, 1, 183),
        "arm": (1, 1, 40), "mips": (1, 2, 8), "mipsle": (1, 1, 8),
    }
    check(data[:4] == b"\x7fELF", "Not ELF")
    order = "little" if data[5] == 1 else "big"
    header = (data[4], data[5], int.from_bytes(data[18:20], order))
    check(header == expected[ipk.target_for(arch)["GOARCH"]], "Incorrect ELF for " + arch)


def check_package(path, digest):
    blob = path.read_bytes()
    check(hashlib.sha256(blob).hexdigest() == digest, "SHA-256 mismatch")
    outer = unpack(blob)
    check(set(outer) == {"debian-binary", "control.tar.gz", "data.tar.gz"}, "IPK layout")
    check(outer["debian-binary"][0] == b"2.0\n", "Invalid IPK version")
    control = unpack(outer["control.tar.gz"][0])
    data = outer["data.tar.gz"][0]
    files = unpack(data)
    fields = BytesParser().parsebytes(control["control"][0])
    check(int(fields["Installed-Size"]) == len(gzip.decompress(data)), "Installed size")
    name, arch = fields["Package"], fields["Architecture"]
    check(name in (ipk.APP, ipk.CORE, ipk.FULL), "Unexpected package")
    version = ipk.APP_VERSION if name == ipk.APP else ipk.VERSION
    check(fields["Version"] == version and path.name == f"{name}_{version}_{arch}.ipk", "Filename")
    for action in ("prerm", "postinst"):
        check(control[action] == (ipk.hook(action), 0o755), action)
    expected = {}
    if name != ipk.CORE:
        expected.update(ipk.read_files(ipk.APP_FILES))
        check("luci-base" in fields["Depends"] and control["postrm"][1] == 0o755, "LuCI metadata")
    if name == ipk.APP:
        check(arch == "all" and ipk.CORE + " (>= " + ipk.VERSION + ")" in fields["Depends"], "LuCI dependency")
    else:
        expected.update(ipk.read_files((ipk.INIT, ipk.CONFIG)))
        check(control["conffiles"][0] == ("/" + ipk.CONFIG + "\n").encode(), "Missing conffile")
        binary, mode = files.pop(ipk.BINARY)
        check(mode == 0o755, "Not executable")
        check_elf(binary, arch)
    check(files == expected, "Payload paths, permissions or content differ from source")
    conflicts = (ipk.APP, ipk.CORE) if name == ipk.FULL else (ipk.FULL,)
    check(set(fields["Conflicts"].split(", ")) == set(conflicts), "Conflicts")


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    root = parser.parse_args().directory
    lines = (root / "SHA256SUMS").read_text(encoding="ascii").splitlines()
    check(bool(lines), "No packages")
    for line in lines:
        digest, name = line.split("  ", 1)
        path = root / name
        check(root.resolve() in path.resolve().parents and path.suffix == ".ipk", name)
        try:
            check_package(path, digest)
        except Exception as exc:
            raise ValueError(f"{name}: {exc}") from exc
    print(f"Verified {len(lines)} packages")


if __name__ == "__main__":
    main()
