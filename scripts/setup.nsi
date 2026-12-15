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
VIAddVersionKey "FileDescription" "Zero DevOps Shell 安装程序"
VIAddVersionKey "LegalCopyright" "Zero DevOps Shell"
Var DataDir

!define MUI_ABORTWARNING
!define MUI_DIRECTORYPAGE_TEXT_TOP "选择应用程序的安装位置。请使用当前用户可写的目录，以便自动更新。安装前请退出正在运行的程序。"
!insertmacro MUI_PAGE_DIRECTORY
!define MUI_DIRECTORYPAGE_VARIABLE $DataDir
!define MUI_PAGE_HEADER_TEXT "选择数据库目录"
!define MUI_PAGE_HEADER_SUBTEXT "数据库、加密密钥和日志将保存在这里。"
!define MUI_DIRECTORYPAGE_TEXT_DESTINATION "数据库目录"
!define MUI_DIRECTORYPAGE_TEXT_TOP "使用原目录可继续使用已有数据。选择空目录将创建新数据库，不会搬迁旧数据。请使用个人专用目录。卸载时保留数据。"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\zero-devops-shell.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_OK "需要 64 位 Windows。"
    Abort
  ${EndIf}
  SetRegView 64
  ReadRegStr $0 HKCU "${KEY}" "InstallLocation"
  StrCmp $0 "" +2
    StrCpy $INSTDIR $0
  ReadRegStr $DataDir HKCU "${KEY}" "DataDir"
  StrCmp $DataDir "" 0 +2
    StrCpy $DataDir "$APPDATA\Zero-DevOps-Shell"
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
  MessageBox MB_OK|MB_ICONSTOP "已有数据库缺少 master.key。请先恢复配套密钥，或选择其他目录。" /SD IDOK
  Abort
invalid:
  MessageBox MB_OK|MB_ICONSTOP "无法写入所选数据目录，请选择其他目录。" /SD IDOK
  Abort
install:
  SetOutPath "$INSTDIR"
  SetOverwrite on
  ClearErrors
  File "..\bin\zero-devops-shell.exe"
  IfErrors failed
  ClearErrors
  FileOpen $0 "$INSTDIR\zds-data.path" w
  IfErrors failed
  FileWriteUTF16LE /BOM $0 "$DataDir"
  FileClose $0
  IfErrors failed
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
  MessageBox MB_OK|MB_ICONSTOP "安装失败。请先退出程序并检查安装目录权限。" /SD IDOK
  Abort
done:
SectionEnd

Section "Uninstall"
  SetRegView 64
  ClearErrors
  Delete "$INSTDIR\zero-devops-shell.exe"
  IfErrors 0 +2
    Abort "请先退出 Zero DevOps Shell。"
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
