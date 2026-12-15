Unicode true
RequestExecutionLevel user
ManifestDPIAware true
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "x64.nsh"
!define PRODUCT "Zero DevOps Shell"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\ZeroDevOpsShell"
Name "Zero DevOps Shell v${VERSION}"
OutFile "..\bin\Zero-DevOps-Shell-Setup-v${VERSION}.exe"
InstallDir "$LOCALAPPDATA\Programs\Zero DevOps Shell"
Icon "..\assets\app.ico"
SetCompressor /SOLID lzma
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${PRODUCT}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "FileDescription" "Zero DevOps Shell Setup"
VIAddVersionKey "LegalCopyright" "Zero DevOps Shell"
Var DataDir
Var PreviousDataDir

!define MUI_ABORTWARNING
!define MUI_DIRECTORYPAGE_TEXT_TOP "$(ZdsAppFolder)"
!insertmacro MUI_PAGE_DIRECTORY
!define MUI_DIRECTORYPAGE_VARIABLE $DataDir
!define MUI_PAGE_HEADER_TEXT "$(ZdsDataTitle)"
!define MUI_PAGE_HEADER_SUBTEXT "$(ZdsDataHelp)"
!define MUI_DIRECTORYPAGE_TEXT_DESTINATION "$(ZdsDataLabel)"
!define MUI_DIRECTORYPAGE_TEXT_TOP "$(ZdsDataDetails)"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\zero-devops-shell.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

LangString ZdsAppFolder ${LANG_SIMPCHINESE} "选择应用程序的安装位置。请使用当前用户可写的目录，以便自动更新。安装前请退出正在运行的程序。"
LangString ZdsAppFolder ${LANG_ENGLISH} "Choose an installation folder you can write to so updates can be installed. Close the app before installing."
LangString ZdsDataTitle ${LANG_SIMPCHINESE} "选择数据库目录"
LangString ZdsDataTitle ${LANG_ENGLISH} "Choose a data folder"
LangString ZdsDataHelp ${LANG_SIMPCHINESE} "数据库、加密密钥和日志将保存在这里。"
LangString ZdsDataHelp ${LANG_ENGLISH} "The database, encryption key, and logs will be saved here."
LangString ZdsDataLabel ${LANG_SIMPCHINESE} "数据库目录"
LangString ZdsDataLabel ${LANG_ENGLISH} "Data folder"
LangString ZdsDataDetails ${LANG_SIMPCHINESE} "使用原目录可继续使用已有数据。选择空目录将自动迁移已有数据库和密钥，原目录保留备份。目标已有数据时不会覆盖。请使用个人专用目录。卸载时保留数据。"
LangString ZdsDataDetails ${LANG_ENGLISH} "Keep the current folder to reuse existing data. An empty folder receives a copy of the existing database and key. Original files are kept. Existing data is never overwritten. Choose a private folder. Uninstalling retains your data."
LangString ZdsNeed64 ${LANG_SIMPCHINESE} "需要 64 位 Windows。"
LangString ZdsNeed64 ${LANG_ENGLISH} "64-bit Windows is required."
LangString ZdsMissingKey ${LANG_SIMPCHINESE} "已有数据库缺少 master.key。请先恢复配套密钥，或选择其他目录。"
LangString ZdsMissingKey ${LANG_ENGLISH} "The existing database has no master.key. Restore its key or select another folder."
LangString ZdsWriteFailed ${LANG_SIMPCHINESE} "无法写入所选数据目录，请选择其他目录。"
LangString ZdsWriteFailed ${LANG_ENGLISH} "Cannot write to the selected data folder. Choose another folder."
LangString ZdsMigrationFailed ${LANG_SIMPCHINESE} "迁移失败。请检查原数据库完整性、目标目录权限和剩余空间。"
LangString ZdsMigrationFailed ${LANG_ENGLISH} "Migration failed. Check database integrity, folder permissions, and free disk space."
LangString ZdsExists ${LANG_SIMPCHINESE} "目标目录已有数据库或密钥，不会覆盖。请保留原目录或选择空目录。"
LangString ZdsExists ${LANG_ENGLISH} "The destination already contains a database or key. Keep the original folder or select an empty one."
LangString ZdsInvalidKey ${LANG_SIMPCHINESE} "原数据库缺少有效的 master.key，请先恢复配套密钥。"
LangString ZdsInvalidKey ${LANG_ENGLISH} "Restore the original master.key before migrating the database."
LangString ZdsLocked ${LANG_SIMPCHINESE} "无法独占读取原数据库，请退出所有程序实例并检查文件权限。"
LangString ZdsLocked ${LANG_ENGLISH} "Cannot lock the database. Close all running instances and check permissions."
LangString ZdsEnvPath ${LANG_SIMPCHINESE} "环境变量 ZDS_DATA_DIR 指定了其他路径。请先取消该变量，再重新安装。"
LangString ZdsEnvPath ${LANG_ENGLISH} "ZDS_DATA_DIR specifies a different location. Unset it before reinstalling."
LangString ZdsInstallFailed ${LANG_SIMPCHINESE} "安装失败。请先退出程序并检查安装目录权限。"
LangString ZdsInstallFailed ${LANG_ENGLISH} "Installation failed. Close the app and check folder permissions."
LangString ZdsCloseFirst ${LANG_SIMPCHINESE} "请先退出 Zero DevOps Shell。"
LangString ZdsCloseFirst ${LANG_ENGLISH} "Close Zero DevOps Shell first."

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
  ${IfNot} ${RunningX64}
    MessageBox MB_OK "$(ZdsNeed64)"
    Abort
  ${EndIf}
  SetRegView 64
  ReadRegStr $0 HKCU "${KEY}" "InstallLocation"
  StrCmp $0 "" +2
    StrCpy $INSTDIR $0
  ReadRegStr $DataDir HKCU "${KEY}" "DataDir"
  StrCmp $DataDir "" 0 +2
    StrCpy $DataDir "$APPDATA\Zero-DevOps-Shell"
  StrCpy $PreviousDataDir $DataDir
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/DATA=" $1
  IfErrors +2
    StrCpy $DataDir $1
FunctionEnd

Section
  SetRegView 64
  ClearErrors
  CreateDirectory "$DataDir"
  IfErrors invalid
  GetTempFileName $0 "$DataDir"
  IfErrors invalid
  Delete "$0"
  IfFileExists "$DataDir\zero-devops.db" 0 install
  IfFileExists "$DataDir\master.key" install
  ReadEnvStr $0 "ZDS_MASTER_KEY"
  StrCmp $0 "" 0 install
  MessageBox MB_OK|MB_ICONSTOP "$(ZdsMissingKey)" /SD IDOK
  Abort
invalid:
  MessageBox MB_OK|MB_ICONSTOP "$(ZdsWriteFailed)" /SD IDOK
  Abort
install:
  SetOutPath "$INSTDIR"
  SetOverwrite on
  ClearErrors
  File "..\bin\zero-devops-shell.exe"
  IfErrors failed
  ClearErrors
  ExecWait '"$INSTDIR\zero-devops-shell.exe" --setup-migrate "$PreviousDataDir\." "$DataDir\."' $1
  IfErrors failed
  StrCmp $1 0 migrated
  StrCpy $2 "$(ZdsMigrationFailed)"
  StrCmp $1 11 0 +2
    StrCpy $2 "$(ZdsExists)"
  StrCmp $1 12 0 +2
    StrCpy $2 "$(ZdsInvalidKey)"
  StrCmp $1 13 0 +2
    StrCpy $2 "$(ZdsLocked)"
  StrCmp $1 14 0 +2
    StrCpy $2 "$(ZdsEnvPath)"
  MessageBox MB_OK|MB_ICONSTOP "$2" /SD IDOK
  SetErrorLevel 2
  Abort
migrated:
  ClearErrors
  GetTempFileName $3 "$INSTDIR"
  IfErrors failed
  FileOpen $0 "$3" w
  IfErrors failed
  FileWriteUTF16LE /BOM $0 "$DataDir"
  FileClose $0
  IfErrors failed
  System::Call 'kernel32::MoveFileExW(w r3, w "$INSTDIR\zds-data.path", i 9) i.r4'
  StrCmp $4 0 failed
  WriteUninstaller "$INSTDIR\Uninstall-ZeroDevOps.exe"
  CreateShortcut "$SMPROGRAMS\${PRODUCT}.lnk" "$INSTDIR\zero-devops-shell.exe"
  CreateShortcut "$DESKTOP\${PRODUCT}.lnk" "$INSTDIR\zero-devops-shell.exe"
  WriteRegStr HKCU "${KEY}" "DisplayName" "${PRODUCT}"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "DataDir" "$DataDir"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\zero-devops-shell.exe"
  WriteRegStr HKCU "${KEY}" "UninstallString" '$\"$INSTDIR\Uninstall-ZeroDevOps.exe$\"'
  Goto done
failed:
  MessageBox MB_OK|MB_ICONSTOP "$(ZdsInstallFailed)" /SD IDOK
  Abort
done:
SectionEnd

Section "Uninstall"
  SetRegView 64
  ClearErrors
  Delete "$INSTDIR\zero-devops-shell.exe"
  IfErrors 0 +2
    Abort "$(ZdsCloseFirst)"
  Delete "$INSTDIR\zds-data.path"
  Delete "$INSTDIR\Uninstall-ZeroDevOps.exe"
  ReadRegStr $0 HKCU "${KEY}" "InstallLocation"
  StrCmp $0 "$INSTDIR" 0 keep
    Delete "$SMPROGRAMS\${PRODUCT}.lnk"
    Delete "$DESKTOP\${PRODUCT}.lnk"
    DeleteRegKey HKCU "${KEY}"
keep:
  RMDir "$INSTDIR"
SectionEnd
