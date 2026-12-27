#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-only
"""Reproducible, allowlisted archives. Never include an outer Git checkout."""
import argparse
import hashlib
from pathlib import Path
import zipfile

ROOT = Path(__file__).resolve().parents[1]
VERSION = "0.1.0"


def tree(path):
    for file in sorted(path.rglob("*")):
        if file.is_file() and not file.is_symlink() and "__pycache__" not in file.parts:
            yield file


def archive(path, entries):
    with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as z:
        for name, file in entries:
            meta = zipfile.ZipInfo(str(name), (2026, 1, 1, 0, 0, 0))
            meta.create_system = 3
            meta.external_attr = (0o100755 if file.stat().st_mode & 0o111 else 0o100644) << 16
            z.writestr(meta, file.read_bytes(), compress_type=zipfile.ZIP_DEFLATED)
    with zipfile.ZipFile(path) as z:
        if z.testzip():
            raise ValueError("Corrupt ZIP")
    print(hashlib.sha256(path.read_bytes()).hexdigest(), path.name)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path, default=ROOT / "out")
    parser.add_argument("kind", choices=("source", "module", "preview"))
    args = parser.parse_args()
    out = args.out
    out.mkdir(parents=True, exist_ok=True)
    if args.kind == "module":
        entries = [(f.relative_to(ROOT / "module"), f) for f in tree(ROOT / "module")]
        for arch in ("arm64", "amd64"):
            entries.append(("bin/bgctl-" + arch, out / ("bgctl-" + arch)))
        entries.append(("LICENSE", ROOT / "LICENSE"))
        archive(out / f"BlockGuard-{VERSION}.zip", entries)
    elif args.kind == "source":
        files = [ROOT / f for f in ("README.md", "AGENTS.md", "HANDOFF.md", "LICENSE", ".gitignore", "go.mod", "Makefile")]
        for d in (".github", "cmd", "docs", "kernel", "module", "packaging", "scripts", "tests"):
            files.extend(tree(ROOT / d))
        archive(out / f"BlockGuard-{VERSION}-source.zip", [(f.relative_to(ROOT), f) for f in files])
    else:
        root = ROOT / "module/webroot"
        text = (root / "index.html").read_text()
        text = text.replace('<html lang="zh-CN">', '<html lang="zh-CN" data-preview>')
        text = text.replace("script-src 'self'; style-src 'self'", "script-src 'unsafe-inline'; style-src 'unsafe-inline'")
        text = text.replace('<link rel="stylesheet" href="style.css">', "<style>" + (root / "style.css").read_text() + "</style>")
        text = text.replace('<script defer src="app.js"></script>', "")
        scripts = (ROOT / "tests/preview.js").read_text() + "\n" + (root / "app.js").read_text()
        text = text.replace("</body>", "<script>" + scripts + "</script></body>")
        (out / "BlockGuard-preview.html").write_text(text)


if __name__ == "__main__":
    main()
