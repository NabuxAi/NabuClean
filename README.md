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
| Windows | Ads, tips, tracking, Copilot and Recall off; programs and games packed smaller; hidden space; slow starts and crashes explained; the fastest DNS; which program holds a file; the right-click menu; devices without a driver |
| Duplicates & Large | Exact duplicates, whole folders that exist twice, large and old files, old downloads |
| Sort & Merge | Gives loose files folders, by type or as an AI suggests from their names; makes one folder out of several |
| Disk Map | Shows as bubbles where the space went |
| Cloud Files | Frees local copies of files that are safely in OneDrive |
| History | Everything it did, with the button that takes sorting and merging back |

## What it never does

- Your own files only go to the Recycle Bin, never away for good. Only caches and temporary files are deleted for good.
- Links are never followed. The Windows folder and your user folders themselves are never deleted, whatever the window
  asks for, and no duplicates are looked for in places like `.git` and `node_modules`.
- What the page "Windows" switches off or packs, it can switch on or unpack again. What cannot come back, such as old
  drivers, says so before you agree.
- Temporary files younger than 3 days stay, and so does everything a running program uses. What may be your own work is
  listed by itself and never ticked beforehand.
- Of a cache that a program runs from, that program's part stays. Old versions of programs, packages of projects nobody has
  touched for a month and the old part of a crowded temp folder are shown, but never ticked beforehand.
- It shows only numbers it measured. A file with several names counts only when its last name would go.
- Your files stay on your computer, and so do their names, with one exception that only you can start: sorting a folder
  with AI sends the names, sizes and months of its loose files to our server, which passes them to a language model and
  stores nothing. Sorting by type sends nothing.
- Once a day it asks our server whether there is a newer version; that can be switched off. What kind of PC it runs on is
  told only if you say yes at the first start, and the window shows exactly what that is before you decide.

## Build

Needs Go 1.26 or newer and Node 22 or newer, on any system:

    ./build.sh            # makes out/NabuClean.exe
    go test ./...         # tests of the engine

`NabuClean.exe -selftest report.json` runs every scan once without a window and writes what it found. It changes nothing
but a few files of its own. With `-only lens,windows` it looks at these parts alone.

`go run ./cmd/headless -scan cleanup` shows on a Windows PC what the rules find, with all paths. With `-clean` it cleans the
lines you name, the same way the window does.

## Where things are

    main.go, window.go    the window
    internal/engine       everything that reads or changes the computer
    ui/src                the interface (Preact); ui/art holds the 3D films, ui/sound the sounds
    art                   where both come from: Blender scenes and a small synthesizer
    cmd/devserver         the interface in a browser with a pretend computer
    cmd/headless          one scan, and if you want one cleaning, without a window
    internal/release      the signed word about a new version; cmd/release publishes one
    site                  the website: the page, the download (for an email address), updates and statistics; site/mirror is its copy in Iran
