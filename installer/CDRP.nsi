Unicode true
Name "CDRP AutoCAD 2014 TEST"
OutFile "$%CDRP_SETUP_OUTPUT%"
InstallDir "$LOCALAPPDATA\Programs\CDRP AutoCAD 2014"
InstallDirRegKey HKCU "Software\CDRP AutoCAD 2014" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma

!include "x64.nsh"
!include "MUI2.nsh"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Section "CDRP"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  ${If} ${RunningX64}
    File "/oname=CDRP.exe" "$%CDRP_BUILD_DIR%\CDRP_x64.exe"
  ${Else}
    File "/oname=CDRP.exe" "$%CDRP_BUILD_DIR%\CDRP_x86.exe"
  ${EndIf}
  File "/oname=README.txt" "$%CDRP_BUILD_DIR%\README.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateDirectory "$SMPROGRAMS\CDRP AutoCAD 2014"
  CreateShortCut "$SMPROGRAMS\CDRP AutoCAD 2014\CDRP.lnk" "$INSTDIR\CDRP.exe"
  WriteRegStr HKCU "Software\CDRP AutoCAD 2014" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CDRP2014" "DisplayName" "CDRP AutoCAD 2014 TEST"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CDRP2014" "UninstallString" '"$INSTDIR\Uninstall.exe"'
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  Delete "$SMPROGRAMS\CDRP AutoCAD 2014\CDRP.lnk"
  RMDir "$SMPROGRAMS\CDRP AutoCAD 2014"
  Delete "$INSTDIR\CDRP.exe"
  Delete "$INSTDIR\README.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "Software\CDRP AutoCAD 2014"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\CDRP2014"
SectionEnd
