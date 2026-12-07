; IAPro Nexus Windows installer (NSIS)
; Built by CI job "Windows NSIS installer". Output: nexus-setup-Windows_x86_64.exe

!include "MUI2.nsh"
!include "WinMessages.nsh"

Name "IAPro Nexus"
OutFile "nexus-setup-Windows_x86_64.exe"
Unicode True
InstallDir "$LOCALAPPDATA\Programs\IAPro Nexus"
RequestExecutionLevel user
SetCompressor /SOLID lzma

!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_LANGUAGE "English"

; The user PATH is edited by PowerShell through the .NET registry API, never in
; NSIS string variables. Those hold at most NSIS_MAX_STRLEN (1024) characters:
; ReadRegStr returned "" for a longer PATH and the installer then replaced the
; whole user PATH with $INSTDIR, and "$0;$INSTDIR" was cut at 1024 characters.
; The script reads the raw value (%VAR% references stay unexpanded), adds or
; removes only the exact $INSTDIR entry and keeps every other entry and its
; order. $INSTDIR goes through an environment variable so a quote in the path
; cannot break the script. If PowerShell fails, PATH is left as it was.
!define PATH_PS `"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "$$ErrorActionPreference='Stop'; $$k=[Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment'); $$d=$$env:NEXUS_INSTDIR.TrimEnd('\'); $$e=@(([string]$$k.GetValue('Path','',[Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)) -split ';' | Where-Object { $$_ }); $$r=@($$e | Where-Object { $$_.TrimEnd('\') -ine $$d });`

Function AddToUserPath
  System::Call 'Kernel32::SetEnvironmentVariable(t "NEXUS_INSTDIR", t "$INSTDIR")'
  nsExec::ExecToLog `${PATH_PS} if ($$r.Count -eq $$e.Count) { $$k.SetValue('Path', (($$e + $$d) -join ';'), 'ExpandString') }"`
  Pop $0
  StrCmp $0 "0" pathAdded
    DetailPrint "Could not add $INSTDIR to the user PATH ($0); PATH was left unchanged."
    Return
  pathAdded:
  SendMessage ${HWND_BROADCAST} ${WM_SETTINGCHANGE} 0 "STR:Environment" /TIMEOUT=5000
FunctionEnd

Function RemoveFromUserPath
  System::Call 'Kernel32::SetEnvironmentVariable(t "NEXUS_INSTDIR", t "$INSTDIR")'
  nsExec::ExecToLog `${PATH_PS} if ($$r.Count -ne $$e.Count) { if ($$r.Count) { $$k.SetValue('Path', ($$r -join ';'), 'ExpandString') } else { $$k.DeleteValue('Path') } }"`
  Pop $0
  StrCmp $0 "0" pathRemoved
    DetailPrint "Could not remove $INSTDIR from the user PATH ($0); PATH was left unchanged."
    Return
  pathRemoved:
  SendMessage ${HWND_BROADCAST} ${WM_SETTINGCHANGE} 0 "STR:Environment" /TIMEOUT=5000
FunctionEnd

Section "IAPro Nexus" SecMain
  SetOutPath "$INSTDIR"
  File "payload\nexus.exe"
  FileOpen $0 "$INSTDIR\.nexus-nsis" w
  FileClose $0
  File /nonfatal "payload\ai.exe"
  File /nonfatal "payload\nexus-desktop.exe"
  File /nonfatal "payload\nexus-hud.exe"

  Call AddToUserPath

  IfFileExists "$INSTDIR\nexus-desktop.exe" 0 skipDesktop
    CreateShortcut "$DESKTOP\IAPro Nexus.lnk" "$INSTDIR\nexus-desktop.exe"
  skipDesktop:

  WriteUninstaller "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\IAPro Nexus" "DisplayName" "IAPro Nexus"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\IAPro Nexus" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\IAPro Nexus" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\IAPro Nexus" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\IAPro Nexus" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\IAPro Nexus" "NoRepair" 1
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\nexus.exe"
  Delete "$INSTDIR\.nexus-nsis"
  Delete "$INSTDIR\ai.exe"
  Delete "$INSTDIR\nexus-desktop.exe"
  Delete "$INSTDIR\nexus-hud.exe"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$DESKTOP\IAPro Nexus.lnk"
  Call RemoveFromUserPath
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\IAPro Nexus"
  RMDir "$INSTDIR"
SectionEnd
