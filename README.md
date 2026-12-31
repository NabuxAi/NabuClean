# NabuClean

A free cleaner for Windows 10 and 11, and for a Mac with macOS 13 or newer: one window, one round button. Installed or portable, in Persian and English.

**نابوکلین** یک پاک‌کنندهٔ رایگان برای ویندوز ۱۰ و ۱۱ و مک (macOS 13 به بعد) است: یک پنجره، یک دکمهٔ گرد. نصبی یا پورتابل، فارسی و انگلیسی.

| Page | What it does |
| --- | --- |
| Checkup | Looks at everything at once, then runs what you left ticked |
| Cleanup | Temporary files, browser and app caches, crash reports, developer caches, recycle bins |
| Protection | Asks Windows Security, the firewall, Windows Update and the drives how they are |
| Performance | Upkeep tasks, startup programs, heavy apps |
| Applications | Uninstall and update (through each app's own uninstaller and winget) |
| Windows | Ads, tips, tracking, Copilot and Recall off; programs and games packed smaller; hidden space; slow starts and crashes explained; the fastest DNS; which program holds a file; the right-click menu; devices without a driver |
| Duplicates & Large | Exact duplicates, whole folders that exist twice, large and old files, old downloads |
| Sort & Merge | Gives loose files folders, by type or as an AI suggests from their names and your wish; makes one folder out of several |
| Disk Map | Shows as bubbles where the space went |
| Cloud Files | Frees local copies of files that are safely in OneDrive |
| History | Everything it did, with the button that takes sorting and merging back |

On every page **Ask AI** answers questions about your computer from what the scans found, and the question mark beside an
item says what it is and whether it can go. It only gives advice; you decide what is removed.

## Download

All files are on the [page of releases](https://github.com/NabuxAi/NabuClean/releases/latest).

| | Installer | Portable |
| --- | --- | --- |
| Windows 10 and 11, 64 bits | `…-windows-setup.exe`: for your account, without administrator rights, with an uninstaller in the list of apps | `…-windows-portable.zip` |
| Mac with macOS 13 or newer, Intel and Apple processors | `…-mac-installer.pkg`: into Applications | `…-mac-portable.zip` |

The portable copy keeps its settings and history in the folder `NabuClean-data` beside it. NabuClean has no paid
certificate yet, so both systems warn once. On Windows press "More info" and "Run anyway". On a Mac open System Settings,
Privacy & Security, and press "Open Anyway".

## On a Mac

The same pages, with what a Mac has in their place:

- **Cleanup**: logs, crash reports, caches of browsers, apps and developer tools (Homebrew, npm, Xcode, …), the Trash.
- **Protection**: Gatekeeper, SIP, XProtect, FileVault, firewall, updates. There is no virus scan; macOS does that itself.
- **Performance**: startup services (LaunchAgents), heavy apps, DNS cache, previews, Finder. Login items stay in System Settings.
- **Applications**: uninstalling moves the app, its caches and settings to the Trash; updates come from Homebrew.
- **Cloud Files**: iCloud Drive.
- The page "Windows", the news about new versions and the statistics are not there. A new version is built or copied by hand.
- Without "Full Disk Access" the Trash and the caches of App Store apps stay unseen. The button on the Cleanup page opens
  the right page of System Settings; macOS lets nobody but you turn that on. Each new build has to be allowed again,
  because it is signed for one computer only.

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
- Your files stay on your computer, and so do their names, with two exceptions that only you can start. Sorting a folder
  with AI sends the names, sizes and months of its loose files and your wish. The assistant asks for permission first; it
  sends your question with sizes, counts and names of programs, or the name, folder and size of the one item you ask about,
  without your user name. Our server passes both to a language model and stores nothing. The assistant only gives advice.
  Sorting by type sends nothing.
- Once a day it asks our server whether there is a newer version; that can be switched off. What kind of PC it runs on is
  told only if you say yes at the first start, and the window shows exactly what that is before you decide.

## Build

Needs Go 1.26 or newer and Node 22 or newer, on any system:

    ./build.sh            # makes out/NabuClean.exe
    go test ./...         # tests of the engine
    ./build-mac.sh        # on a Mac with Apple's command line tools: makes out/NabuClean.app
    ./build.sh release       # also the installer and the portable copy; the installer needs NSIS (makensis)
    ./build-mac.sh release   # the same for a Mac, for Intel and Apple processors
    mkdir -p out/t && TMPDIR=$PWD/out/t go test -tags mac ./internal/engine   # the engine with the real parts of a Mac

`NabuClean.exe -selftest report.json` runs every scan once without a window and writes what it found. It changes nothing
but a few files of its own. With `-only lens,windows` it looks at these parts alone.

`go run ./cmd/headless -scan cleanup` shows on a Windows PC what the rules find, with all paths. With `-clean` it cleans the
lines you name, the same way the window does.

## Where things are

    app.go                the door between window and engine; main.go and window.go open it on Windows, main_mac.go on a Mac
    internal/engine       everything that reads or changes the computer
    *_windows.go, *_mac.go   what differs; the build tag "mac" chooses the real Mac, without it a pretend computer for tests
    ui/src                the interface (Preact); ui/art holds the 3D films, ui/sound the sounds
    art                   where both come from: Blender scenes and a small synthesizer
    cmd/devserver         the interface in a browser with a pretend computer
    cmd/headless          one scan, and if you want one cleaning, without a window
    internal/release      the signed word about a new version; cmd/release publishes one
    site                  the website: the page, the download (for an email address), updates and statistics; site/mirror is its copy in Iran
