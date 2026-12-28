; Whether this account can write to the folder RemoteArc is to be installed in
; (installer.nsi). The installer runs as the person, without an administrator,
; so a folder at the root of another drive, or the folder a previous install
; used on a drive that is gone, cannot be written. Without this check NSIS only
; finds out at the first file, with "Error opening file for writing" and Abort,
; Retry and Ignore. The folder page now asks before it lets the person go on,
; and a silent install stops with an error instead of installing anywhere else.
;
; One exception is NSIS's own: a `/D=` folder on a drive that is not there is
; dropped before any of this runs, and the install goes to the folder it would
; have used without `/D=`. A one-click update is not affected: its `/D=` is the
; folder the running app is in, so its drive is there.
;
; Included from installer.nsi after $DefaultInstallDir is declared.

!define REMOTEARC_FOLDER_NOT_WRITABLE "RemoteArc can't be installed in this folder. The drive isn't there, or Windows doesn't let this account write to it."
!define REMOTEARC_NOT_A_DRIVE "RemoteArc needs a folder of its own, not a whole drive."
!define REMOTEARC_USE_DEFAULT "Use the default folder instead?"

; 1 when `$INSTDIR` can be created and written to, else 0
Var InstallDirWritable

; Sets $InstallDirWritable. Leaves no folder or file behind that was not there
; before.
Function RemoteArcCanWriteInstallDir
  Push $R0 ; the nearest folder that already existed
  Push $R1 ; a folder on the way down, or the test file's handle

  StrCpy $R0 $INSTDIR
  ${DoUntil} ${FileExists} "$R0\*.*"
    StrCpy $R1 $R0
    ${GetParent} $R0 $R0
    ; A drive that is not there, or a path with no parent left
    ${If} $R0 == ""
    ${OrIf} $R0 == $R1
      StrCpy $R0 ""
      ${ExitDo}
    ${EndIf}
  ${Loop}

  StrCpy $InstallDirWritable 0
  ${If} $R0 != ""
    ClearErrors
    CreateDirectory "$INSTDIR"
    ${IfNot} ${Errors}
      FileOpen $R1 "$INSTDIR\.remotearc-write-test" w
      ${IfNot} ${Errors}
        FileClose $R1
        Delete "$INSTDIR\.remotearc-write-test"
        StrCpy $InstallDirWritable 1
      ${EndIf}
    ${EndIf}

    ; Remove the folders this made, which are empty, up to the one that was there
    StrCpy $R1 $INSTDIR
    ${DoWhile} $R1 != $R0
      RMDir "$R1"
      ${GetParent} $R1 $R1
      ${IfThen} $R1 == "" ${|} ${ExitDo} ${|}
    ${Loop}
  ${EndIf}
  ClearErrors

  Pop $R1
  Pop $R0
FunctionEnd

; The folder page's pre function. The folder a previous install used, on a drive
; that is gone or no longer lets this account write, is not offered as if it
; were fine: the person is asked whether to use the default one instead.
Function RemoteArcDirectoryPre
  ${IfThen} $PassiveMode = 1 ${|} Abort ${|}
  ${If} $DefaultInstallDir == ""
  ${OrIf} $INSTDIR == $DefaultInstallDir
    Return
  ${EndIf}
  Call RemoteArcCanWriteInstallDir
  ${If} $InstallDirWritable <> 1
    MessageBox MB_ICONEXCLAMATION|MB_YESNO "${REMOTEARC_FOLDER_NOT_WRITABLE}$\n$\n$INSTDIR$\n$\n${REMOTEARC_USE_DEFAULT}$\n$DefaultInstallDir" IDNO remotearc_keep_previous
      StrCpy $INSTDIR $DefaultInstallDir
    remotearc_keep_previous:
  ${EndIf}
FunctionEnd

; The folder page's leave function: stays on the page while the folder cannot be
; written, and offers to put the default folder back in the box.
Function RemoteArcDirectoryLeave
  ; NSIS's own checks, which `DirVerify leave` hands to this function: 1 is a
  ; folder NSIS will not install in, such as the root of a drive, and 2 is not
  ; enough space
  Push $0
  GetInstDirError $0
  ${If} $0 = 2
    Pop $0
    MessageBox MB_ICONEXCLAMATION|MB_OK "There isn't enough free space on this drive. Choose a folder on another drive."
    Abort
  ${EndIf}
  ; $1 is what the message says is wrong
  Push $1
  StrCpy $1 "${REMOTEARC_FOLDER_NOT_WRITABLE}"
  ${If} $0 = 1
    StrCpy $InstallDirWritable 0
    ; A drive's root, such as D:\, is three characters long
    StrLen $0 $INSTDIR
    ${If} $0 <= 3
      StrCpy $1 "${REMOTEARC_NOT_A_DRIVE}"
    ${EndIf}
  ${Else}
    Call RemoteArcCanWriteInstallDir
  ${EndIf}
  ${If} $InstallDirWritable <> 1
    ${If} $DefaultInstallDir == ""
    ${OrIf} $INSTDIR == $DefaultInstallDir
      MessageBox MB_ICONEXCLAMATION|MB_OK "$1$\n$\nChoose another folder."
    ${Else}
      MessageBox MB_ICONEXCLAMATION|MB_YESNO "$1$\n$\n${REMOTEARC_USE_DEFAULT}$\n$DefaultInstallDir" IDNO remotearc_keep
        StrCpy $INSTDIR $DefaultInstallDir
        ; 1019 is the folder box on the directory page
        FindWindow $0 "#32770" "" $HWNDPARENT
        GetDlgItem $0 $0 1019
        SendMessage $0 ${WM_SETTEXT} 0 "STR:$INSTDIR"
      remotearc_keep:
    ${EndIf}
    Pop $1
    Pop $0
    Abort
  ${EndIf}
  Pop $1
  Pop $0
FunctionEnd

; For installs that skip the folder page (/S and /P): one that cannot write to
; its folder stops before it starts. A silent one says so on the console and
; exits with 1, so whatever started it knows; it never shows a box to wait on.
Function RemoteArcCheckInstallDirUnattended
  Call RemoteArcCanWriteInstallDir
  ${If} $InstallDirWritable <> 1
    ${If} ${Silent}
      !insertmacro WriteErrorToConsole "${REMOTEARC_FOLDER_NOT_WRITABLE} ($INSTDIR)$\n"
    ${Else}
      MessageBox MB_ICONSTOP "${REMOTEARC_FOLDER_NOT_WRITABLE}$\n$\n$INSTDIR"
    ${EndIf}
    SetErrorLevel 1
    Quit
  ${EndIf}
FunctionEnd
