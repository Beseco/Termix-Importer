@echo off
setlocal

echo ============================================
echo   Termix Importer - Setup
echo ============================================
echo.

:: Check Python
where python >nul 2>&1
if errorlevel 1 (
    where pythonw >nul 2>&1
    if errorlevel 1 (
        echo ERROR: Python not found in PATH.
        echo Please install Python 3.10+ from https://python.org
        echo Make sure to check "Add Python to PATH" during install.
        pause
        exit /b 1
    )
)

:: Verify tkinter
python -c "import tkinter" >nul 2>&1
if errorlevel 1 (
    echo ERROR: tkinter not available.
    echo Please install Python with tkinter support.
    pause
    exit /b 1
)

echo [OK] Python found
python --version

:: Create Desktop shortcut
set "SCRIPT_DIR=%~dp0"
set "DESKTOP=%USERPROFILE%\Desktop"
set "SHORTCUT=%DESKTOP%\Termix Importer.bat"

echo.
echo Creating desktop shortcut...

(
    echo @echo off
    echo set "PYTHONPATH=%SCRIPT_DIR%src"
    echo start "" pythonw -m termix_importer.app
) > "%SHORTCUT%"

echo [OK] Desktop shortcut created: %SHORTCUT%

:: Create Start Menu shortcut
set "STARTMENU=%APPDATA%\Microsoft\Windows\Start Menu\Programs"
set "STARTSHORTCUT=%STARTMENU%\Termix Importer.bat"

(
    echo @echo off
    echo set "PYTHONPATH=%SCRIPT_DIR%src"
    echo start "" pythonw -m termix_importer.app
) > "%STARTSHORTCUT%"

echo [OK] Start Menu shortcut created

echo.
echo ============================================
echo   Setup complete!
echo.
echo   Start via:
echo     - Desktop shortcut "Termix Importer"
echo     - Start Menu "Termix Importer"
echo     - Or run: run.bat
echo ============================================
echo.
pause
