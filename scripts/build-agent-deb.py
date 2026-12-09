#!/usr/bin/env python3
"""Build accessguard-agent_VERSION_amd64.deb without dpkg-deb (Windows-friendly).

Requires: go (cross-compile linux/amd64), Python 3.
PAM module is skipped on non-Linux hosts.
"""
from __future__ import annotations

import argparse
import gzip
import hashlib
import io
import os
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
from pathlib import Path


def write_ar(archive: Path, members: list[tuple[str, bytes]]) -> None:
    """Write a System V ar archive (dpkg format)."""
    with archive.open("wb") as f:
        f.write(b"!<arch>\n")
        for name, data in members:
            header = (
                name.encode("ascii").ljust(16)
                + b"0".ljust(12)
                + b"0".ljust(6)
                + b"0".ljust(6)
                + b"100644".ljust(8)
                + str(len(data)).encode("ascii").ljust(10)
                + b"`\n"
            )
            f.write(header)
            f.write(data)
            if len(data) % 2 == 1:
                f.write(b"\n")


def add_file(tar: tarfile.TarFile, arcname: str, data: bytes, mode: int = 0o644) -> None:
    info = tarfile.TarInfo(name=arcname)
    info.size = len(data)
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    tar.addfile(info, io.BytesIO(data))


def add_path(tar: tarfile.TarFile, path: Path, arcname: str, mode: int | None = None) -> None:
    data = path.read_bytes()
    if mode is None:
        mode = 0o755 if path.suffix == "" and "bin" in str(path.parent) else 0o644
        if path.name in ("postinst", "prerm", "postrm"):
            mode = 0o755
        if path.suffix == ".service" or path.name.endswith(".example"):
            mode = 0o644
        if path.name == "accessguard-agent":
            mode = 0o755
    add_file(tar, arcname, data, mode)


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("version")
    ap.add_argument("--root", default=None)
    ap.add_argument("--out-dir", default=None)
    args = ap.parse_args()
    version = args.version
    root = Path(args.root or Path(__file__).resolve().parents[1])
    out_dir = Path(args.out_dir or root / "dist")
    out_dir.mkdir(parents=True, exist_ok=True)

    pkg = f"accessguard-agent_{version}_amd64.deb"
    deb_path = out_dir / pkg

    with tempfile.TemporaryDirectory(prefix="ag-deb-") as tmp:
        stage = Path(tmp) / "stage"
        shutil.copytree(root / "packaging" / "agent-deb", stage)

        control = (stage / "DEBIAN" / "control").read_text(encoding="utf-8").replace("__VERSION__", version)
        # Soften Depends: PAM .so may be absent when built on Windows
        control = control.replace(", libpam0g", "")
        (stage / "DEBIAN" / "control").write_text(control, encoding="utf-8", newline="\n")

        example = stage / "usr" / "share" / "accessguard" / "agent.json.example"
        example.write_text(
            example.read_text(encoding="utf-8").replace("__VERSION__", version),
            encoding="utf-8",
            newline="\n",
        )

        for script in ("postinst", "prerm", "postrm"):
            p = stage / "DEBIAN" / script
            p.write_text(p.read_text(encoding="utf-8").replace("\r\n", "\n"), encoding="utf-8", newline="\n")
            p.chmod(p.stat().st_mode | stat.S_IEXEC)

        bin_dir = stage / "usr" / "bin"
        bin_dir.mkdir(parents=True, exist_ok=True)
        agent_bin = bin_dir / "accessguard-agent"
        print("==> go build linux/amd64")
        env = os.environ.copy()
        env["CGO_ENABLED"] = "0"
        env["GOOS"] = "linux"
        env["GOARCH"] = "amd64"
        subprocess.check_call(
            [
                "go",
                "build",
                "-trimpath",
                "-ldflags",
                f"-s -w -X main.Version={version}",
                "-o",
                str(agent_bin),
                "./cmd/agent",
            ],
            cwd=root / "agent",
            env=env,
        )

        # Installed-Size KiB (approx)
        total = sum(f.stat().st_size for f in stage.rglob("*") if f.is_file())
        size_kb = max(1, total // 1024)
        ctrl_text = (stage / "DEBIAN" / "control").read_text(encoding="utf-8")
        if "Installed-Size:" not in ctrl_text:
            ctrl_text = ctrl_text.rstrip() + f"\nInstalled-Size: {size_kb}\n"
        else:
            lines = []
            for line in ctrl_text.splitlines():
                if line.startswith("Installed-Size:"):
                    lines.append(f"Installed-Size: {size_kb}")
                else:
                    lines.append(line)
            ctrl_text = "\n".join(lines) + "\n"
        (stage / "DEBIAN" / "control").write_text(ctrl_text, encoding="utf-8", newline="\n")

        # control.tar.gz
        ctrl_buf = io.BytesIO()
        with tarfile.open(fileobj=ctrl_buf, mode="w") as tar:
            for name in ("control", "postinst", "prerm", "postrm"):
                p = stage / "DEBIAN" / name
                if not p.exists():
                    continue
                mode = 0o755 if name != "control" else 0o644
                add_file(tar, f"./{name}", p.read_bytes().replace(b"\r\n", b"\n"), mode)
        control_tar_gz = gzip.compress(ctrl_buf.getvalue(), mtime=0)

        # data.tar.gz
        data_buf = io.BytesIO()
        with tarfile.open(fileobj=data_buf, mode="w") as tar:
            # directories
            for d in (
                "./usr",
                "./usr/bin",
                "./usr/share",
                "./usr/share/accessguard",
                "./lib",
                "./lib/systemd",
                "./lib/systemd/system",
            ):
                info = tarfile.TarInfo(name=d)
                info.type = tarfile.DIRTYPE
                info.mode = 0o755
                info.uid = info.gid = 0
                tar.addfile(info)

            add_file(tar, "./usr/bin/accessguard-agent", agent_bin.read_bytes(), 0o755)
            add_file(
                tar,
                "./usr/share/accessguard/agent.json.example",
                example.read_bytes().replace(b"\r\n", b"\n"),
                0o644,
            )
            svc = stage / "lib" / "systemd" / "system" / "accessguard-agent.service"
            add_file(
                tar,
                "./lib/systemd/system/accessguard-agent.service",
                svc.read_bytes().replace(b"\r\n", b"\n"),
                0o644,
            )
        data_tar_gz = gzip.compress(data_buf.getvalue(), mtime=0)

        debian_binary = b"2.0\n"
        write_ar(
            deb_path,
            [
                ("debian-binary", debian_binary),
                ("control.tar.gz", control_tar_gz),
                ("data.tar.gz", data_tar_gz),
            ],
        )

    digest = hashlib.sha256(deb_path.read_bytes()).hexdigest()
    print(f"OK: {deb_path}")
    print(f"sha256: {digest}")
    print(f"size: {deb_path.stat().st_size}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
