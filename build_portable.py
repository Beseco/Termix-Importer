"""Build a portable distribution of Termix Importer.

Creates a self-contained folder with embedded Python + tkinter + the app,
runnable on any Windows PC without Python installed.

Usage:
    python build_portable.py

Output:
    dist/TermixImporter/
        Start.bat             <-- double-click to launch
        python/               <-- embedded Python runtime + tkinter
        src/                  <-- application source
"""

from __future__ import annotations

import io
import os
import platform
import shutil
import ssl
import struct
import sys
import urllib.request
import zipfile
from pathlib import Path

ROOT = Path(__file__).parent
DIST = ROOT / "dist" / "TermixImporter"
SRC = ROOT / "src"

# Detect current Python version for matching embeddable package
PY_MAJOR = sys.version_info.major
PY_MINOR = sys.version_info.minor
PY_MICRO = sys.version_info.micro


def find_python_url() -> str:
    """Find the matching embeddable Python package URL."""
    version = f"{PY_MAJOR}.{PY_MINOR}.{PY_MICRO}"
    arch = "amd64" if struct.calcsize("P") == 8 else "win32"
    url = f"https://www.python.org/ftp/python/{version}/python-{version}-embed-{arch}.zip"
    return version, url


def download_python(target: Path) -> str:
    """Download and extract Python embeddable package. Returns version string."""
    version, url = find_python_url()
    print(f"Downloading Python {version} embeddable package...")
    print(f"  URL: {url}")

    # Bypass corporate proxy for python.org
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        resp = opener.open(url, timeout=120)
    except Exception:
        print("  Proxy bypass failed, trying direct...")
        resp = urllib.request.urlopen(url, timeout=120)

    data = resp.read()
    print(f"  Downloaded {len(data) / 1024 / 1024:.1f} MB")

    target.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(io.BytesIO(data)) as zf:
        zf.extractall(target)

    # Enable imports by editing the ._pth file
    pth_files = list(target.glob("python*._pth"))
    for pth in pth_files:
        content = pth.read_text()
        content = content.replace("#import site", "import site")
        content += "\n../src\n"
        pth.write_text(content)

    print(f"  Extracted to {target}")
    return version


def add_tkinter(target: Path) -> None:
    """Copy tkinter from the running Python installation into the embedded package."""
    print("Adding tkinter...")

    # Find source Python installation
    py_home = Path(sys.executable).parent
    if (py_home / "Lib" / "tkinter").exists():
        py_root = py_home
    else:
        # Try parent (e.g. pythoncore-3.14-64 layout)
        for candidate in py_home.parent.glob("pythoncore-*"):
            if (candidate / "Lib" / "tkinter").exists():
                py_root = candidate
                break
        else:
            py_root = py_home

    # 1. Copy tkinter Python package
    tkinter_src = py_root / "Lib" / "tkinter"
    if not tkinter_src.exists():
        print(f"  WARNING: tkinter not found at {tkinter_src}")
        print("  The portable build will not include tkinter.")
        return

    tkinter_dst = target / "Lib" / "tkinter"
    shutil.copytree(tkinter_src, tkinter_dst, dirs_exist_ok=True)
    print(f"  Copied tkinter package from {tkinter_src}")

    # 2. Copy _tkinter.pyd and tcl/tk DLLs
    dlls_src = py_root / "DLLs"
    for dll_name in ["_tkinter.pyd", "tcl86t.dll", "tk86t.dll", "zlib1.dll"]:
        src = dlls_src / dll_name
        if src.exists():
            shutil.copy2(src, target / dll_name)
            print(f"  Copied {dll_name}")
        else:
            print(f"  WARNING: {dll_name} not found at {src}")

    # 3. Copy tcl/tk data files
    tcl_src = py_root / "tcl"
    if tcl_src.exists():
        tcl_dst = target / "tcl"
        shutil.copytree(tcl_src, tcl_dst, dirs_exist_ok=True)
        print(f"  Copied tcl/tk data ({sum(1 for _ in tcl_dst.rglob('*'))} files)")

    # 4. Update ._pth to include Lib directory
    pth_files = list(target.glob("python*._pth"))
    for pth in pth_files:
        content = pth.read_text()
        if "Lib" not in content:
            content += "\nLib\n"
            pth.write_text(content)


def copy_source(target: Path) -> None:
    """Copy application source to dist."""
    print("Copying application source...")

    src_target = target / "src"
    if src_target.exists():
        shutil.rmtree(src_target)

    for pkg in ["termix_importer", "pyVim", "pyVmomi", "nmap"]:
        src_pkg = SRC / pkg
        if src_pkg.exists():
            shutil.copytree(
                src_pkg, src_target / pkg,
                ignore=shutil.ignore_patterns("__pycache__", "*.pyc"),
            )
            print(f"  Copied {pkg}")


def create_launcher(target: Path) -> None:
    """Create batch launchers."""
    bat_content = (
        '@echo off\r\n'
        'set "DIR=%~dp0"\r\n'
        'set "PYTHONPATH=%DIR%src"\r\n'
        'set "TCL_LIBRARY=%DIR%python\\tcl\\tcl8.6"\r\n'
        'set "TK_LIBRARY=%DIR%python\\tcl\\tk8.6"\r\n'
        'start "" "%DIR%python\\pythonw.exe" -m termix_importer.app\r\n'
    )

    for name in ["Start.bat", "TermixImporter.bat"]:
        bat = target / name
        bat.write_text(bat_content, encoding="utf-8")
        print(f"  Created {name}")


def create_readme(target: Path) -> None:
    """Create quick-start readme."""
    readme = target / "README.txt"
    readme.write_text(
        "Termix Importer - Portable Edition\r\n"
        "===================================\r\n\r\n"
        "Double-click 'Start.bat' to launch.\r\n\r\n"
        "No Python installation required - everything is included.\r\n\r\n"
        "Settings are saved to: %USERPROFILE%\\.termix-importer.json\r\n\r\n"
        "More info: https://github.com/Termix-SSH/Termix-Importer\r\n",
        encoding="utf-8",
    )


def main():
    print("=" * 60)
    print("  Termix Importer — Portable Build")
    print("=" * 60)
    print()

    if DIST.exists():
        print("Cleaning previous build...")
        shutil.rmtree(DIST)
    DIST.mkdir(parents=True, exist_ok=True)

    py_dir = DIST / "python"
    version = download_python(py_dir)
    add_tkinter(py_dir)
    copy_source(DIST)

    print("Creating launchers...")
    create_launcher(DIST)
    create_readme(DIST)

    total_size = sum(f.stat().st_size for f in DIST.rglob("*") if f.is_file())
    size_mb = total_size / 1024 / 1024

    print()
    print("=" * 60)
    print(f"  Build successful!  (Python {version})")
    print(f"  Location: {DIST}")
    print(f"  Size:     {size_mb:.1f} MB")
    print()
    print(f"  To distribute: zip the '{DIST.name}' folder")
    print(f"  To run:        double-click Start.bat")
    print("=" * 60)


if __name__ == "__main__":
    main()
