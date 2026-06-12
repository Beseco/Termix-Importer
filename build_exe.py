"""Build a standalone .exe using PyInstaller.

Usage:
    pip install pyinstaller
    python build_exe.py

This creates dist/TermixImporter.exe — a single file that runs without
Python installed. All bundled libraries (pyVim, pyVmomi, nmap wrapper)
are included automatically.
"""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).parent
SRC = ROOT / "src"

# PyInstaller spec
PYINSTALLER_ARGS = [
    sys.executable, "-m", "PyInstaller",
    "--onefile",
    "--windowed",                       # No console window
    "--name", "TermixImporter",
    "--icon", "NONE",                   # Replace with .ico path if available

    # Add all source packages
    "--paths", str(SRC),
    "--add-data", f"{SRC / 'pyVim'};pyVim",
    "--add-data", f"{SRC / 'pyVmomi'};pyVmomi",
    "--add-data", f"{SRC / 'nmap'};nmap",

    # Hidden imports (discovered at runtime)
    "--hidden-import", "termix_importer.providers.vmware",
    "--hidden-import", "termix_importer.providers.proxmox",
    "--hidden-import", "termix_importer.providers.csv_provider",
    "--hidden-import", "termix_importer.providers.netscan",
    "--hidden-import", "termix_importer.gui.vmware_tab",
    "--hidden-import", "termix_importer.gui.proxmox_tab",
    "--hidden-import", "termix_importer.gui.csv_tab",
    "--hidden-import", "termix_importer.gui.scan_tab",

    # Entry point
    str(SRC / "termix_importer" / "app.py"),
]

print("Building TermixImporter.exe ...")
print(f"Command: {' '.join(PYINSTALLER_ARGS)}")
print()

result = subprocess.run(PYINSTALLER_ARGS)

if result.returncode == 0:
    exe_path = ROOT / "dist" / "TermixImporter.exe"
    if exe_path.exists():
        size_mb = exe_path.stat().st_size / (1024 * 1024)
        print(f"\nBuild successful!")
        print(f"  {exe_path}")
        print(f"  Size: {size_mb:.1f} MB")
    else:
        print("\nBuild completed but exe not found at expected location.")
        print("Check the dist/ folder.")
else:
    print(f"\nBuild failed with exit code {result.returncode}")
    sys.exit(1)
