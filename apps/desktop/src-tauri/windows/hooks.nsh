; What RemoteArc adds to Tauri's Windows installer (tauri.conf.json: bundle,
; windows, nsis, installerHooks).
;
; The Agent that the app starts runs from the install folder, and goes on after
; the app has quit, so that this computer stays connected. Windows does not let
; an installer write over a program that runs: an update left the old
; remotelink.exe there, without a word when it ran silently. It does let a
; program that runs be renamed. So the old one is set aside under another name
; and goes on, and the app starts the new one, which takes over from it
; (src/lib/agent-upgrade.ts). Nothing is ended here: ending every
; remotelink.exe would end the Agent's background copy too, and take this
; computer offline.
;
; What was set aside is deleted when it no longer runs: by the next update, by
; the uninstaller, or by the app when it opens (src/setup.rs). Not with
; /REBOOTOK, which needs an administrator and makes the installer ask for a
; restart.

!macro NSIS_HOOK_PREINSTALL
  Delete "$INSTDIR\remotelink-old-*.exe"
  ${If} ${FileExists} "$INSTDIR\remotelink.exe"
    Push $0
    ClearErrors
    ; It cannot be opened for writing while it runs.
    FileOpen $0 "$INSTDIR\remotelink.exe" a
    ${If} ${Errors}
      StrCpy $0 1
      ${While} ${FileExists} "$INSTDIR\remotelink-old-$0.exe"
        IntOp $0 $0 + 1
      ${EndWhile}
      Rename "$INSTDIR\remotelink.exe" "$INSTDIR\remotelink-old-$0.exe"
    ${Else}
      FileClose $0
    ${EndIf}
    Pop $0
  ${EndIf}
  ClearErrors
!macroend

!macro NSIS_HOOK_PREUNINSTALL
  Delete "$INSTDIR\remotelink-old-*.exe"
  ClearErrors
!macroend
