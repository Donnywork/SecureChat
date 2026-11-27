Unicode True
Name "Secure Chat"
OutFile "..\build\packages\SecureChat-windows-x64.exe"
InstallDir "$LOCALAPPDATA\Programs\Secure Chat"
RequestExecutionLevel user
Page directory
Page instfiles
Section
  SetOutPath "$INSTDIR"
  File /oname=secure-chat.exe "..\build\secure-chat"
  SetOutPath "$INSTDIR\notices"
  File "..\build\$%SC_PACKAGE_STAGE%\notices\*.txt"
  CreateShortcut "$SMPROGRAMS\Secure Chat.lnk" "$INSTDIR\secure-chat.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"
SectionEnd
Section "Uninstall"
  Delete "$SMPROGRAMS\Secure Chat.lnk"
  Delete "$INSTDIR\secure-chat.exe"
  Delete "$INSTDIR\uninstall.exe"
  Delete "$INSTDIR\notices\*.txt"
  RMDir "$INSTDIR\notices"
  RMDir "$INSTDIR"
SectionEnd
