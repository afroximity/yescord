; Yescord installer. Build: makensis -DVERSION=3.0.0 installer/yescord.nsi
; Silent: yescord-setup.exe /S   (used by the built-in updater)
Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma
RequestExecutionLevel admin

!ifndef VERSION
  !error "pass -DVERSION=x.y.z"
!endif
!define APP "Yescord"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Yescord"
!define RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"

!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "FileFunc.nsh"

Name "${APP} ${VERSION}"
OutFile "..\dist\yescord-setup-${VERSION}.exe"
InstallDir "$PROGRAMFILES64\Yescord"
ShowInstDetails nevershow
ShowUninstDetails nevershow
BrandingText "${APP} ${VERSION}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "CompanyName" "afroximity"
VIAddVersionKey "FileDescription" "${APP} Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "afroximity"

!define MUI_ICON "yescord.ico"
!define MUI_UNICON "yescord.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION StartTray

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "Turkish"
!insertmacro MUI_LANGUAGE "English"

LangString NeedX64 ${LANG_TURKISH} "Yescord yalnızca 64 bit Windows'ta çalışır."
LangString NeedX64 ${LANG_ENGLISH} "Yescord needs 64-bit Windows."
LangString NeedWin ${LANG_TURKISH} "Yescord için Windows 10 veya üstü gerekir."
LangString NeedWin ${LANG_ENGLISH} "Yescord needs Windows 10 or later."
LangString SvcFailed ${LANG_TURKISH} "Yescord hizmeti kurulamadı. Antivirüs yazılımınız engelliyor olabilir."
LangString SvcFailed ${LANG_ENGLISH} "The Yescord service could not be installed. Your antivirus may be blocking it."
LangString KeepSettings ${LANG_TURKISH} "Ayarlarınız ve alan adı listeniz de silinsin mi?"
LangString KeepSettings ${LANG_ENGLISH} "Also delete your settings and domain list?"

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIf} ${IsNativeARM64}
    MessageBox MB_ICONSTOP "$(NeedX64)" /SD IDOK
    Abort
  ${EndIf}
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP "$(NeedWin)" /SD IDOK
    Abort
  ${EndIf}
  SetRegView 64
  ; Upgrades always land where the program already is.
  ReadRegStr $0 HKLM "${UNINST_KEY}" "InstallLocation"
  ${If} $0 != ""
    StrCpy $INSTDIR $0
  ${EndIf}
FunctionEnd

Function un.onInit
  SetRegView 64
FunctionEnd

; Starts the tray as the logged-in user, not elevated like the installer.
Function StartTray
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\yescord.exe"'
FunctionEnd

Section "Yescord"
  SetShellVarContext all
  SetOutPath "$INSTDIR"

  ; Upgrade: stop the running service (this also stops the engine and
  ; unloads the driver, so their files can be replaced).
  ${If} ${FileExists} "$INSTDIR\yescord.exe"
    nsExec::Exec '"$INSTDIR\yescord.exe" stop'
    Pop $0
  ${EndIf}
  nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM goodbyedpi.exe'
  Pop $0

  ; A running tray keeps yescord.exe open. A running program can be renamed
  ; but not overwritten, so move it aside; the tray switches to the new
  ; version by itself and the leftover is deleted on the next service start.
  Delete "$INSTDIR\yescord.exe.old*"
  ${If} ${FileExists} "$INSTDIR\yescord.exe"
    System::Call 'kernel32::GetTickCount()i.r1'
    Rename "$INSTDIR\yescord.exe" "$INSTDIR\yescord.exe.old$1"
  ${EndIf}

  File "..\build\yescord.exe"
  SetOutPath "$INSTDIR\engine"
  File "..\vendor-bin\engine\goodbyedpi.exe"
  File "..\vendor-bin\engine\WinDivert.dll"
  File "..\vendor-bin\engine\WinDivert64.sys"
  SetOutPath "$INSTDIR\lists"
  File "..\lists\yescord-list.txt"
  SetOutPath "$INSTDIR\licenses"
  File "..\vendor-bin\licenses\*.txt"
  SetOutPath "$INSTDIR"

  ; Remove Yescord 1.x / 2.x (old services, Python tray, MSI package).
  nsExec::Exec '"$INSTDIR\yescord.exe" migrate'
  Pop $0

  nsExec::Exec '"$INSTDIR\yescord.exe" install'
  Pop $0
  ${If} $0 != 0
    MessageBox MB_ICONSTOP "$(SvcFailed)" /SD IDOK
    SetErrorLevel 2
    Abort
  ${EndIf}

  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKLM "${RUN_KEY}" "Yescord" '"$INSTDIR\yescord.exe" tray'
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayName" "${APP}"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINST_KEY}" "Publisher" "afroximity"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\yescord.exe"
  WriteRegStr HKLM "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINST_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKLM "${UNINST_KEY}" "EstimatedSize" "$0"

  CreateShortcut "$SMPROGRAMS\Yescord.lnk" "$INSTDIR\yescord.exe"
SectionEnd

Section "Uninstall"
  SetShellVarContext all
  StrCpy $R0 ""
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(KeepSettings)" /SD IDNO IDNO +2
  StrCpy $R0 " --purge"

  ; Stops and removes the service, the engine and the WinDivert driver.
  nsExec::Exec '"$INSTDIR\yescord.exe" uninstall$R0'
  Pop $0
  nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM yescord.exe'
  Pop $0
  Sleep 800

  DeleteRegValue HKLM "${RUN_KEY}" "Yescord"
  DeleteRegKey HKLM "${UNINST_KEY}"
  Delete "$SMPROGRAMS\Yescord.lnk"
  RMDir /r "$INSTDIR\engine"
  RMDir /r "$INSTDIR\lists"
  RMDir /r "$INSTDIR\licenses"
  Delete "$INSTDIR\yescord.exe"
  Delete "$INSTDIR\yescord.exe.old*"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
