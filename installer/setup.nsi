; Installer. Build with ./build.sh.
; Silent: <slug>-setup-<version>.exe /S   (used by the built-in updater)
Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma
RequestExecutionLevel admin

!ifndef VERSION
  !error "pass -DVERSION=x.y.z"
!endif
; APP = display name, ID = technical identity, SLUG = lower-case ID. All come
; from internal/brand/brand.env through build.sh.
!ifndef APP | ID | SLUG | PUBLISHER
  !error "pass -DAPP -DID -DSLUG -DPUBLISHER (use build.sh)"
!endif
!define EXE "${SLUG}.exe"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${ID}"
!define RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"

!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "FileFunc.nsh"

Name "${APP} ${VERSION}"
OutFile "..\dist\${SLUG}-setup-${VERSION}.exe"
InstallDir "$PROGRAMFILES64\${APP}"
ShowInstDetails nevershow
ShowUninstDetails nevershow
BrandingText "${APP} ${VERSION}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "CompanyName" "${PUBLISHER}"
VIAddVersionKey "FileDescription" "${APP} Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "${PUBLISHER}"

!define MUI_ICON "app.ico"
!define MUI_UNICON "app.ico"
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

LangString NeedX64 ${LANG_TURKISH} "${APP} yalnızca 64 bit Windows'ta çalışır."
LangString NeedX64 ${LANG_ENGLISH} "${APP} needs 64-bit Windows."
LangString NeedWin ${LANG_TURKISH} "${APP} için Windows 10 veya üstü gerekir."
LangString NeedWin ${LANG_ENGLISH} "${APP} needs Windows 10 or later."
LangString SvcFailed ${LANG_TURKISH} "${APP} hizmeti kurulamadı. Antivirüs yazılımınız engelliyor olabilir."
LangString SvcFailed ${LANG_ENGLISH} "The ${APP} service could not be installed. Your antivirus may be blocking it."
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
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\${EXE}"'
FunctionEnd

Section "${APP}"
  SetShellVarContext all
  SetOutPath "$INSTDIR"

  ; Upgrade: stop the running service (this also stops the engine and
  ; unloads the driver, so their files can be replaced).
  ${If} ${FileExists} "$INSTDIR\${EXE}"
    ; Use the incoming recovery code, not an older installed rollback bug.
    InitPluginsDir
    SetOutPath "$PLUGINSDIR"
    File /oname=setup-helper.exe "..\build\${EXE}"
    nsExec::Exec '"$PLUGINSDIR\setup-helper.exe" stop'
    Pop $0
    SetOutPath "$INSTDIR"
    ${If} $0 != 0
      MessageBox MB_ICONSTOP "$(SvcFailed)" /SD IDOK
      SetErrorLevel 2
      Abort
    ${EndIf}
  ${EndIf}
  nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM goodbyedpi.exe'
  Pop $0

  ; Hand-run setup: close the tray so the new one starts clean. A silent
  ; update leaves it alone (see below); nobody is there to start it again.
  ${IfNot} ${Silent}
    nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM ${EXE}'
    Pop $0
    Sleep 500
  ${EndIf}

  ; A running tray keeps ${EXE} open. A running program can be renamed
  ; but not overwritten, so move it aside; the tray switches to the new
  ; version by itself and the leftover is deleted on the next service start.
  Delete "$INSTDIR\${EXE}.old*"
  ${If} ${FileExists} "$INSTDIR\${EXE}"
    System::Call 'kernel32::GetTickCount()i.r1'
    Rename "$INSTDIR\${EXE}" "$INSTDIR\${EXE}.old$1"
  ${EndIf}

  File "..\build\${EXE}"
  SetOutPath "$INSTDIR\engine"
  File "..\vendor-bin\engine\goodbyedpi.exe"
  File "..\vendor-bin\engine\WinDivert.dll"
  File "..\vendor-bin\engine\WinDivert64.sys"
  SetOutPath "$INSTDIR\dnscrypt"
  File "..\vendor-bin\dnscrypt\dnscrypt-proxy.exe"
  SetOutPath "$INSTDIR\lists"
  File "..\lists\hosts.txt"
  SetOutPath "$INSTDIR\licenses"
  File "..\vendor-bin\licenses\*.txt"
  SetOutPath "$INSTDIR"

  ; Remove afroximity's Yescord 1.x / 2.x (old services, Python tray, MSI package).
  nsExec::Exec '"$INSTDIR\${EXE}" migrate'
  Pop $0

  nsExec::Exec '"$INSTDIR\${EXE}" install'
  Pop $0
  ${If} $0 != 0
    MessageBox MB_ICONSTOP "$(SvcFailed)" /SD IDOK
    SetErrorLevel 2
    Abort
  ${EndIf}

  WriteUninstaller "$INSTDIR\uninstall.exe"
  ; The install command applies the persisted startup preference (service + tray).
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayName" "${APP}"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINST_KEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKLM "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINST_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKLM "${UNINST_KEY}" "EstimatedSize" "$0"

  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXE}"
SectionEnd

Section "Uninstall"
  SetShellVarContext all
  StrCpy $R0 ""
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(KeepSettings)" /SD IDNO IDNO +2
  StrCpy $R0 " --purge"

  ; Stops and removes the service, the engine and the WinDivert driver.
  nsExec::Exec '"$INSTDIR\${EXE}" uninstall$R0'
  Pop $0
  ${If} $0 != 0
    MessageBox MB_ICONSTOP "$(SvcFailed)" /SD IDOK
    SetErrorLevel 2
    Abort
  ${EndIf}
  nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM ${EXE}'
  Pop $0
  Sleep 800

  DeleteRegValue HKLM "${RUN_KEY}" "${ID}"
  DeleteRegKey HKLM "${UNINST_KEY}"
  Delete "$SMPROGRAMS\${APP}.lnk"
  RMDir /r "$INSTDIR\engine"
  RMDir /r "$INSTDIR\dnscrypt"
  RMDir /r "$INSTDIR\lists"
  RMDir /r "$INSTDIR\licenses"
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\${EXE}.old*"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
