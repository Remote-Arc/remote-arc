; The start menu and desktop shortcuts, named RemoteArc (installer.nsi:
; DISPLAYNAME). This replaces the `shortcuts.nsh` that tauri-bundler 2.11.1
; writes next to its template, which names them after `productName`, "Remote
; Arc". `productName` stays as it is, because the install folder and the
; uninstall entry are named after it, and changing it would install a second
; copy next to the first.
;
; A shortcut an earlier version made under the old name is renamed, so there is
; still one, and whatever the person changed on it stays. One they deleted is
; not made again where Tauri would not make it either: an update (/UPDATE) and
; /NS make none.
;
; Included from installer.nsi after the variables it reads are declared:
; $AppStartMenuFolder, $WixUninstallKey, $UpdateMode, $NoShortcutMode and
; $OldMainBinaryName.

; Whether an existing shortcut was renamed or pointed at the new main binary
Var ShortcutMigrated

; Result of the `IsShortcutTarget` checks, 1 when the shortcut points at the given target
Var ShortcutTargetMatches

; Pops 1 when `shortcut` opens this installation's app, under the main binary
; name it has now or the one an earlier version used.
!macro RemoteArcIsOurShortcut shortcut
  !insertmacro IsShortcutTarget "${shortcut}" "$INSTDIR\${MAINBINARYNAME}.exe"
  Pop $ShortcutTargetMatches
  ${If} $ShortcutTargetMatches <> 1
  ${AndIf} $OldMainBinaryName != ""
    !insertmacro IsShortcutTarget "${shortcut}" "$INSTDIR\$OldMainBinaryName"
    Pop $ShortcutTargetMatches
  ${EndIf}
  Push $ShortcutTargetMatches
!macroend

; In folder `dir`: renames our shortcut from the old name to the new one, or
; points one under the new name at the new main binary. Sets $ShortcutMigrated
; to 1 when the folder had one of ours.
!macro RemoteArcMigrateShortcut dir
  ${If} ${FileExists} "${dir}\${PRODUCTNAME}.lnk"
    !insertmacro RemoteArcIsOurShortcut "${dir}\${PRODUCTNAME}.lnk"
    Pop $ShortcutTargetMatches
    ${If} $ShortcutTargetMatches = 1
      ${If} ${FileExists} "${dir}\${DISPLAYNAME}.lnk"
        Delete "${dir}\${PRODUCTNAME}.lnk"
      ${Else}
        Rename "${dir}\${PRODUCTNAME}.lnk" "${dir}\${DISPLAYNAME}.lnk"
      ${EndIf}
    ${EndIf}
  ${EndIf}
  ${If} ${FileExists} "${dir}\${DISPLAYNAME}.lnk"
    !insertmacro RemoteArcIsOurShortcut "${dir}\${DISPLAYNAME}.lnk"
    Pop $ShortcutTargetMatches
    ${If} $ShortcutTargetMatches = 1
      !insertmacro SetShortcutTarget "${dir}\${DISPLAYNAME}.lnk" "$INSTDIR\${MAINBINARYNAME}.exe"
      !insertmacro SetLnkAppUserModelId "${dir}\${DISPLAYNAME}.lnk"
      StrCpy $ShortcutMigrated 1
    ${EndIf}
  ${EndIf}
  ClearErrors
!macroend

; Removes our shortcut called `name` from folder `dir`, for the uninstaller.
!macro RemoteArcDeleteShortcut dir name
  !insertmacro IsShortcutTarget "${dir}\${name}.lnk" "$INSTDIR\${MAINBINARYNAME}.exe"
  Pop $ShortcutTargetMatches
  ${If} $ShortcutTargetMatches = 1
    !insertmacro UnpinShortcut "${dir}\${name}.lnk"
    Delete "${dir}\${name}.lnk"
  ${EndIf}
!macroend

Function CreateOrUpdateStartMenuShortcut
  StrCpy $ShortcutMigrated 0
  !if "${STARTMENUFOLDER}" != ""
    !insertmacro RemoteArcMigrateShortcut "$SMPROGRAMS\$AppStartMenuFolder"
  !endif
  !insertmacro RemoteArcMigrateShortcut "$SMPROGRAMS"

  ${If} $ShortcutMigrated = 1
    Return
  ${EndIf}

  ; Skip creating shortcut if in update mode or no shortcut mode
  ; but always create if migrating from wix
  ${If} $WixUninstallKey == ""
    ${If} $UpdateMode = 1
    ${OrIf} $NoShortcutMode = 1
      Return
    ${EndIf}
  ${EndIf}

  !if "${STARTMENUFOLDER}" != ""
    CreateDirectory "$SMPROGRAMS\$AppStartMenuFolder"
    CreateShortcut "$SMPROGRAMS\$AppStartMenuFolder\${DISPLAYNAME}.lnk" "$INSTDIR\${MAINBINARYNAME}.exe"
    !insertmacro SetLnkAppUserModelId "$SMPROGRAMS\$AppStartMenuFolder\${DISPLAYNAME}.lnk"
  !else
    CreateShortcut "$SMPROGRAMS\${DISPLAYNAME}.lnk" "$INSTDIR\${MAINBINARYNAME}.exe"
    !insertmacro SetLnkAppUserModelId "$SMPROGRAMS\${DISPLAYNAME}.lnk"
  !endif
FunctionEnd

Function CreateOrUpdateDesktopShortcut
  StrCpy $ShortcutMigrated 0
  !insertmacro RemoteArcMigrateShortcut "$DESKTOP"
  ${If} $ShortcutMigrated = 1
    Return
  ${EndIf}

  ; Skip creating shortcut if in update mode or no shortcut mode
  ; but always create if migrating from wix
  ${If} $WixUninstallKey == ""
    ${If} $UpdateMode = 1
    ${OrIf} $NoShortcutMode = 1
      Return
    ${EndIf}
  ${EndIf}

  CreateShortcut "$DESKTOP\${DISPLAYNAME}.lnk" "$INSTDIR\${MAINBINARYNAME}.exe"
  !insertmacro SetLnkAppUserModelId "$DESKTOP\${DISPLAYNAME}.lnk"
FunctionEnd
