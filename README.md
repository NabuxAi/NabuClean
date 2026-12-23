# NabuClean

A free cleaner for Windows 10 and 11: one window, one round button, one file without an installer. Persian and English.

**نابوکلین** یک پاک‌کنندهٔ رایگان برای ویندوز ۱۰ و ۱۱ است: یک پنجره، یک دکمهٔ گرد، یک فایل بدون نصب. فارسی و انگلیسی.

| Page | What it does |
| --- | --- |
| Checkup | Looks at everything at once, then runs what you left ticked |
| Cleanup | Temporary files, browser and app caches, crash reports, developer caches, recycle bins |
| Protection | Asks Windows Security, the firewall, Windows Update and the drives how they are |
| Performance | Upkeep tasks, startup programs, heavy apps |
| Applications | Uninstall and update (through each app's own uninstaller and winget) |
| Extra Files | Exact duplicates, large and old files, old downloads |
| Disk Map | Shows as bubbles where the space went |
| Cloud Files | Frees local copies of files that are safely in OneDrive |

## What it never does

- Your own files only go to the Recycle Bin, never away for good. Only caches and temporary files are deleted for good.
- Links are never followed, and nothing in Windows, Program Files or a folder with a project under git is touched.
- Temporary files younger than 3 days stay, and so does everything a running program uses. What may be your own work is
  listed by itself and never ticked beforehand.
- It shows only numbers it measured. It sends nothing anywhere.

## Build

Needs Go 1.26 or newer and Node 22 or newer, on any system:

    ./build.sh            # makes out/NabuClean.exe
    go test ./...         # tests of the engine

`NabuClean.exe -selftest report.json` runs every scan once without a window, changes nothing and writes what it found.

## Where things are

    main.go, window.go    the window
    internal/engine       everything that reads or changes the computer
    ui/src                the interface (Preact); ui/art holds the 3D films, ui/sound the sounds
    art                   where both come from: Blender scenes and a small synthesizer
    cmd/devserver         the interface in a browser with a pretend computer
