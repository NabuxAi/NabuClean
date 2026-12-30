; The installer for Windows: for one user, without administrator rights, so that NabuClean can also renew itself there.
; build.sh release calls it. Quietly: setup.exe /S, and Uninstall.exe /S keeps the settings.
!include MUI2.nsh
!include LogicLib.nsh
!include WinVer.nsh
!include x64.nsh

!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\NabuClean"
Name "$(Program)"
OutFile "..\out\NabuClean-${VERSION}-windows-setup.exe"
RequestExecutionLevel user
SetCompressor /SOLID lzma
InstallDir "$LOCALAPPDATA\Programs\NabuClean"
InstallDirRegKey HKCU "${KEY}" "InstallLocation"
BrandingText "NabuClean ${VERSION}"
VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=0 "ProductName" "NabuClean"
VIAddVersionKey /LANG=0 "FileDescription" "NabuClean Setup"
VIAddVersionKey /LANG=0 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "LegalCopyright" "Nabu"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "side.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "side.bmp"
!define MUI_COMPONENTSPAGE_NODESC
!define MUI_ABORTWARNING
!define MUI_LANGDLL_ALWAYSSHOW
!define MUI_FINISHPAGE_RUN "$INSTDIR\NabuClean.exe"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Farsi"
!insertmacro MUI_RESERVEFILE_LANGDLL

LangString Old ${LANG_ENGLISH} "NabuClean needs Windows 10 or 11 with 64 bits."
LangString Old ${LANG_FARSI} "نابوکلین ویندوز ۱۰ یا ۱۱ از نوع ۶۴ بیتی لازم دارد."
LangString Open ${LANG_ENGLISH} "NabuClean is still open. Close it and try again."
LangString Open ${LANG_FARSI} "نابوکلین هنوز باز است. آن را ببندید و دوباره امتحان کنید."
LangString Program ${LANG_ENGLISH} "NabuClean"
LangString Program ${LANG_FARSI} "نابوکلین"
LangString Desktop ${LANG_ENGLISH} "Shortcut on the desktop"
LangString Desktop ${LANG_FARSI} "میان‌بر روی دسکتاپ"
LangString Data ${LANG_ENGLISH} "Delete the settings and the history too? Without the history, sorting and merging can no longer be taken back."
LangString Data ${LANG_FARSI} "تنظیمات و تاریخچه هم پاک شود؟ بدون تاریخچه دیگر نمی‌شود مرتب‌سازی و ادغام را برگرداند."

; A running program cannot be exchanged. It is asked for, never ended by force: it may be in the middle of its work.
!macro WaitUntilClosed
  ${Do}
    ${IfNot} ${FileExists} "$INSTDIR\NabuClean.exe"
      ${ExitDo}
    ${EndIf}
    ClearErrors
    FileOpen $0 "$INSTDIR\NabuClean.exe" a
    ${IfNot} ${Errors}
      FileClose $0
      ${ExitDo}
    ${EndIf}
    ${If} ${Cmd} `MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(Open)" /SD IDCANCEL IDCANCEL`
      SetErrorLevel 2
      Abort
    ${EndIf}
  ${Loop}
!macroend

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP "$(Old)" /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
  !insertmacro MUI_LANGDLL_DISPLAY
FunctionEnd

Section "$(Program)" Main
  SectionIn RO
  !insertmacro WaitUntilClosed
  SetOutPath "$INSTDIR"
  File "..\out\NabuClean.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\NabuClean.lnk" "$INSTDIR\NabuClean.exe"
  ; no version here: the program renews itself and this entry would tell the old one
  WriteRegStr HKCU "${KEY}" "DisplayName" "NabuClean"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\NabuClean.exe"
  WriteRegStr HKCU "${KEY}" "Publisher" "Nabu"
  WriteRegStr HKCU "${KEY}" "URLInfoAbout" "https://clean.nabuxai.com"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
  SectionGetSize ${Main} $0
  WriteRegDWORD HKCU "${KEY}" "EstimatedSize" $0
SectionEnd

Section "$(Desktop)"
  CreateShortcut "$DESKTOP\NabuClean.lnk" "$INSTDIR\NabuClean.exe"
SectionEnd

Function un.onInit
  !insertmacro MUI_UNGETLANGUAGE
FunctionEnd

; Only what came with the installer and what the program made is removed, never a whole folder somebody may have chosen.
Section "Uninstall"
  !insertmacro WaitUntilClosed
  Delete "$INSTDIR\NabuClean.exe"
  Delete "$INSTDIR\NabuClean.exe.old"
  Delete "$INSTDIR\NabuClean.exe.new"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\NabuClean.lnk"
  Delete "$DESKTOP\NabuClean.lnk"
  DeleteRegKey HKCU "${KEY}"
  ${If} ${FileExists} "$LOCALAPPDATA\NabuClean\*.*"
  ${AndIf} ${Cmd} `MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(Data)" /SD IDNO IDYES`
    RMDir /r "$LOCALAPPDATA\NabuClean"
  ${EndIf}
SectionEnd
