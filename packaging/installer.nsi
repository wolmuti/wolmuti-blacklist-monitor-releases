; Wolmuti Blacklist Monitor - installer Windows.
; Chi lo apre resta il suo utente: solo la copia in Programmi, per tutti, gira con il permesso di amministratore (/MACHINE).
; Così le cose di quell'utente (vecchia copia, avvio automatico) si sistemano anche se la password è di un altro amministratore.
Unicode true
!include MUI2.nsh
!include LogicLib.nsh
!include FileFunc.nsh
!include WordFunc.nsh
!include x64.nsh
!include nsDialogs.nsh
!define EXE "WolmutiBlacklistMonitor.exe"
!define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define GROUP "Wolmuti Software"
!define LINK "Wolmuti Blacklist Monitor.lnk"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\WolmutiBlacklistMonitor"
Name "Wolmuti Blacklist Monitor BETA"
OutFile "${OUT}"
!uninstfinalize 'sh "${FIRMA}" "%1"' = 0
InstallDir "$PROGRAMFILES64\Wolmuti Blacklist Monitor"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "Wolmuti Blacklist Monitor BETA"
VIProductVersion "${VI}"
VIAddVersionKey /LANG=1033 ProductName "Wolmuti Blacklist Monitor"
VIAddVersionKey /LANG=1033 CompanyName "wolmuti"
VIAddVersionKey /LANG=1033 LegalCopyright "(c) 2026 wolmuti"
VIAddVersionKey /LANG=1033 FileDescription "Wolmuti Blacklist Monitor BETA"
VIAddVersionKey /LANG=1033 FileVersion "${VERSION}"
VIAddVersionKey /LANG=1033 ProductVersion "${VERSION}"
!define MUI_ICON "${RES}\icon.ico"
!define MUI_UNICON "${RES}\icon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "${RES}\side.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "${RES}\side.bmp"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\WolmutiBlacklistMonitor.exe"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "$(LIC)"
Page custom ChoicePage ChoiceDone
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Italian"
!insertmacro MUI_LANGUAGE "French"
!insertmacro MUI_LANGUAGE "Portuguese"
!insertmacro MUI_LANGUAGE "Spanish"
!insertmacro MUI_RESERVEFILE_LANGDLL
LicenseLangString LIC ${LANG_ENGLISH} "${LIC}\EN.txt"
LicenseLangString LIC ${LANG_ITALIAN} "${LIC}\IT.txt"
LicenseLangString LIC ${LANG_FRENCH} "${LIC}\FR.txt"
LicenseLangString LIC ${LANG_PORTUGUESE} "${LIC}\PT.txt"
LicenseLangString LIC ${LANG_SPANISH} "${LIC}\ES.txt"
LangString RUNNING ${LANG_ENGLISH} "Wolmuti Blacklist Monitor is running. Close it with Quit, then press Retry. If other users have it open, they must close it too."
LangString RUNNING ${LANG_ITALIAN} "Wolmuti Blacklist Monitor è aperto. Chiudilo con Esci, poi premi Riprova. Se è aperto anche in altri account, va chiuso anche lì."
LangString RUNNING ${LANG_FRENCH} "Wolmuti Blacklist Monitor est ouvert. Ferme-le avec Quitter, puis appuie sur Réessayer. S’il est ouvert dans d’autres comptes, ferme-le là aussi."
LangString RUNNING ${LANG_PORTUGUESE} "O Wolmuti Blacklist Monitor está aberto. Fecha-o com Sair e depois prime Repetir. Se estiver aberto noutras contas, fecha-o lá também."
LangString RUNNING ${LANG_SPANISH} "Wolmuti Blacklist Monitor está abierto. Ciérralo con Salir y pulsa Reintentar. Si está abierto en otras cuentas, ciérralo también allí."
LangString KEEP ${LANG_ENGLISH} "Also delete your mailbox list, saved passwords, log and settings? This cannot be undone."
LangString KEEP ${LANG_ITALIAN} "Vuoi cancellare anche elenco delle caselle, password salvate, registro e impostazioni? Non si può annullare."
LangString KEEP ${LANG_FRENCH} "Supprimer aussi ta liste de boîtes mail, les mots de passe enregistrés, le journal et paramètres ? Cette action est irréversible."
LangString KEEP ${LANG_PORTUGUESE} "Apagar também a tua lista de caixas de correio, as palavras-passe guardadas, o registo e definições? Não é possível anular."
LangString KEEP ${LANG_SPANISH} "¿Borrar también tu lista de buzones, las contraseñas guardadas, el registro y ajustes? No se puede deshacer."
LangString WRONG ${LANG_ENGLISH} "This file is for computers with an ARM processor. Download the x64 version from wolmuti.com."
LangString WRONG ${LANG_ITALIAN} "Questo file è per i computer con processore ARM. Scarica la versione x64 da wolmuti.com."
LangString WRONG ${LANG_FRENCH} "Ce fichier est destiné aux ordinateurs avec un processeur ARM. Télécharge la version x64 sur wolmuti.com."
LangString WRONG ${LANG_PORTUGUESE} "Este ficheiro é para computadores com processador ARM. Descarrega a versão x64 em wolmuti.com."
LangString WRONG ${LANG_SPANISH} "Este archivo es para ordenadores con procesador ARM. Descarga la versión x64 en wolmuti.com."
LangString BETTER ${LANG_ENGLISH} "This computer has an ARM processor: the arm64 version on wolmuti.com works better. Continue anyway?"
LangString BETTER ${LANG_ITALIAN} "Questo computer ha un processore ARM: la versione arm64 su wolmuti.com funziona meglio. Vuoi continuare lo stesso?"
LangString BETTER ${LANG_FRENCH} "Cet ordinateur a un processeur ARM : la version arm64 sur wolmuti.com fonctionne mieux. Continuer quand même ?"
LangString BETTER ${LANG_PORTUGUESE} "Este computador tem um processador ARM: a versão arm64 em wolmuti.com funciona melhor. Continuar mesmo assim?"
LangString BETTER ${LANG_SPANISH} "Este ordenador tiene un procesador ARM: la versión arm64 de wolmuti.com funciona mejor. ¿Continuar de todos modos?"
LangString FAILED ${LANG_ENGLISH} "The files could not be copied. The previous version is still there. Free some disk space and try again."
LangString FAILED ${LANG_ITALIAN} "Non è stato possibile copiare i file. La versione precedente è rimasta al suo posto. Libera spazio sul disco e riprova."
LangString FAILED ${LANG_FRENCH} "Les fichiers n’ont pas pu être copiés. La version précédente est toujours là. Libère de l’espace disque et réessaie."
LangString FAILED ${LANG_PORTUGUESE} "Não foi possível copiar os ficheiros. A versão anterior continua instalada. Liberta espaço no disco e tenta de novo."
LangString FAILED ${LANG_SPANISH} "No se han podido copiar los archivos. La versión anterior sigue instalada. Libera espacio en el disco e inténtalo de nuevo."
LangString C_T ${LANG_ENGLISH} "Who will use it?"
LangString C_T ${LANG_ITALIAN} "Chi lo userà?"
LangString C_T ${LANG_FRENCH} "Qui va l’utiliser ?"
LangString C_T ${LANG_PORTUGUESE} "Quem o vai usar?"
LangString C_T ${LANG_SPANISH} "¿Quién lo va a usar?"
LangString C_S ${LANG_ENGLISH} "Your data stays in your account either way."
LangString C_S ${LANG_ITALIAN} "I tuoi dati restano comunque nel tuo account."
LangString C_S ${LANG_FRENCH} "Tes données restent dans ton compte dans tous les cas."
LangString C_S ${LANG_PORTUGUESE} "Os teus dados ficam sempre na tua conta."
LangString C_S ${LANG_SPANISH} "Tus datos se quedan en tu cuenta en ambos casos."
LangString C_ALL ${LANG_ENGLISH} "For all users of the computer"
LangString C_ALL ${LANG_ITALIAN} "Per tutti gli utenti del computer"
LangString C_ALL ${LANG_FRENCH} "Pour tous les utilisateurs de l’ordinateur"
LangString C_ALL ${LANG_PORTUGUESE} "Para todos os utilizadores do computador"
LangString C_ALL ${LANG_SPANISH} "Para todos los usuarios del equipo"
LangString C_ALLX ${LANG_ENGLISH} "Windows asks for an administrator’s permission and shows an unknown publisher: Microsoft does not recognise our signature."
LangString C_ALLX ${LANG_ITALIAN} "Windows chiede il permesso di un amministratore e mostra un autore sconosciuto: la nostra firma non è riconosciuta da Microsoft."
LangString C_ALLX ${LANG_FRENCH} "Windows demande l’autorisation d’un administrateur et affiche un éditeur inconnu : Microsoft ne reconnaît pas notre signature."
LangString C_ALLX ${LANG_PORTUGUESE} "O Windows pede a permissão de um administrador e mostra um fornecedor desconhecido: a Microsoft não reconhece a nossa assinatura."
LangString C_ALLX ${LANG_SPANISH} "Windows pide el permiso de un administrador y muestra un editor desconocido: Microsoft no reconoce nuestra firma."
LangString C_ME ${LANG_ENGLISH} "Only for me"
LangString C_ME ${LANG_ITALIAN} "Solo per me"
LangString C_ME ${LANG_FRENCH} "Seulement pour moi"
LangString C_ME ${LANG_PORTUGUESE} "Só para mim"
LangString C_ME ${LANG_SPANISH} "Solo para mí"
LangString C_MEX ${LANG_ENGLISH} "If you do not have that permission. Other users will not see the program."
LangString C_MEX ${LANG_ITALIAN} "Se non hai quel permesso. Gli altri utenti non vedranno il programma."
LangString C_MEX ${LANG_FRENCH} "Si tu n’as pas cette autorisation. Les autres utilisateurs ne verront pas le programme."
LangString C_MEX ${LANG_PORTUGUESE} "Se não tens essa permissão. Os outros utilizadores não verão o programa."
LangString C_MEX ${LANG_SPANISH} "Si no tienes ese permiso. Los demás usuarios no verán el programa."
LangString C_OLD ${LANG_ENGLISH} "You already have a copy just for you. With the first choice it is moved, and your mailboxes, log and settings stay."
LangString C_OLD ${LANG_ITALIAN} "Hai già una copia solo per te. Con la prima scelta viene spostata; caselle, registro e impostazioni restano."
LangString C_OLD ${LANG_FRENCH} "Tu as déjà une copie rien que pour toi. Avec le premier choix, elle est déplacée ; boîtes, journal et paramètres restent."
LangString C_OLD ${LANG_PORTUGUESE} "Já tens uma cópia só para ti. Com a primeira escolha ela é movida; caixas, registo e definições ficam."
LangString C_OLD ${LANG_SPANISH} "Ya tienes una copia solo para ti. Con la primera opción se mueve; buzones, registro y ajustes se quedan."
LangString MOVE ${LANG_ENGLISH} "Install Wolmuti Blacklist Monitor for all users of the computer? An administrator’s permission is needed. Your data stays. With No, it stays only for you."
LangString MOVE ${LANG_ITALIAN} "Vuoi installare Wolmuti Blacklist Monitor per tutti gli utenti del computer? Serve il permesso di un amministratore. I tuoi dati restano. Con No resta solo per te."
LangString MOVE ${LANG_FRENCH} "Installer Wolmuti Blacklist Monitor pour tous les utilisateurs de l’ordinateur ? Il faut l’autorisation d’un administrateur. Tes données restent. Avec Non, il reste seulement pour toi."
LangString MOVE ${LANG_PORTUGUESE} "Instalar o Wolmuti Blacklist Monitor para todos os utilizadores do computador? É precisa a permissão de um administrador. Os teus dados ficam. Com Não, fica só para ti."
LangString MOVE ${LANG_SPANISH} "¿Instalar Wolmuti Blacklist Monitor para todos los usuarios del equipo? Hace falta el permiso de un administrador. Tus datos se quedan. Con No, se queda solo para ti."
LangString ONLYME ${LANG_ENGLISH} "The administrator’s permission was not given. Install it only for you?"
LangString ONLYME ${LANG_ITALIAN} "Il permesso di amministratore non è stato dato. Vuoi installarlo solo per te?"
LangString ONLYME ${LANG_FRENCH} "L’autorisation d’administrateur n’a pas été donnée. L’installer seulement pour toi ?"
LangString ONLYME ${LANG_PORTUGUESE} "A permissão de administrador não foi dada. Instalar só para ti?"
LangString ONLYME ${LANG_SPANISH} "No se ha dado el permiso de administrador. ¿Instalarlo solo para ti?"
LangString NOADM ${LANG_ENGLISH} "The administrator’s permission is needed. Nothing has changed: the program and your data are in place."
LangString NOADM ${LANG_ITALIAN} "Serve il permesso di un amministratore. Non è cambiato nulla: programma e dati sono al loro posto."
LangString NOADM ${LANG_FRENCH} "L’autorisation d’un administrateur est nécessaire. Rien n’a changé : programme et données sont en place."
LangString NOADM ${LANG_PORTUGUESE} "É precisa a permissão de um administrador. Nada mudou: programa e dados estão no lugar."
LangString NOADM ${LANG_SPANISH} "Hace falta el permiso de un administrador. No ha cambiado nada: programa y datos siguen en su sitio."
LangString OTHERS ${LANG_ENGLISH} "These users also have a copy of their own, which was not touched. They can remove it from Windows Settings, Apps:"
LangString OTHERS ${LANG_ITALIAN} "Anche questi utenti hanno una copia propria, che non è stata toccata. Possono toglierla da Impostazioni di Windows, App:"
LangString OTHERS ${LANG_FRENCH} "Ces utilisateurs ont aussi leur propre copie, qui n’a pas été touchée. Ils peuvent la supprimer dans Paramètres de Windows, Applications :"
LangString OTHERS ${LANG_PORTUGUESE} "Estes utilizadores também têm uma cópia própria, que não foi alterada. Podem removê-la em Definições do Windows, Aplicações:"
LangString OTHERS ${LANG_SPANISH} "Estos usuarios también tienen su propia copia, que no se ha tocado. Pueden quitarla en Configuración de Windows, Aplicaciones:"
Var UPD   ; yes: chiamato dal programma che si aggiorna
Var MODE  ; all o me
Var TOK   ; non vuoto: siamo la parte con il permesso di amministratore
Var QUIET ; yes: nessuna domanda (prove e installazioni automatiche)
Var MINE  ; cartella della copia di questo utente, se c'è
Var MACH  ; cartella della copia per tutti, se c'è
Var OK
Var RALL
Var RME

; aspetta che il programma aperto si chiuda
!macro WAITCLOSE un
Function ${un}WaitClose
  StrCpy $1 0
  again:
  StrCpy $2 "$INSTDIR\${EXE}"
  IfFileExists $2 0 free
  ClearErrors
  FileOpen $0 $2 a
  IfErrors busy
  FileClose $0
  Goto free
  busy:
  IntOp $1 $1 + 1
  Sleep 500
  ${If} $1 < 40
    ${If} $UPD == "yes"
    ${OrIf} $QUIET == "yes"
    ${OrIf} $1 < 4
      Goto again
    ${EndIf}
  ${EndIf}
  ${If} $QUIET != "yes"
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(RUNNING)" IDRETRY retry
  ${EndIf}
  SetErrorLevel 2
  Quit
  retry:
  StrCpy $1 0
  Goto again
  free:
FunctionEnd
!macroend
!insertmacro WAITCLOSE ""
!insertmacro WAITCLOSE "un."

!macro REMOVEFILES DIR
  Delete "${DIR}\${EXE}"
  Delete "${DIR}\wbm.exe"
  Delete "${DIR}\*.old"
  Delete "${DIR}\LICENZA-LICENSE.txt"
  Delete "${DIR}\THIRD-PARTY.txt"
  Delete "${DIR}\Wolmuti-Blacklist-Monitor-*.pdf"
  Delete "${DIR}\uninstall.exe"
  RMDir "${DIR}"
!macroend
; il gruppo del menu sparisce solo se non contiene altri programmi
!macro REMOVELINKS
  Delete "$SMPROGRAMS\${LINK}"
  Delete "$SMPROGRAMS\${GROUP}\${LINK}"
  RMDir "$SMPROGRAMS\${GROUP}"
!macroend

Function .onInit
  SetRegView 64
  SetShellVarContext current
  StrCpy $TOK ""
  StrCpy $QUIET "no"
  StrCpy $UPD "yes"
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/UPDATE" $1
  ${If} ${Errors}
    StrCpy $UPD "no"
  ${EndIf}
  ClearErrors
  ${GetOptions} $0 "/NOASK" $1
  ${IfNot} ${Errors}
    StrCpy $QUIET "yes"
  ${EndIf}
  ClearErrors
  ${GetOptions} $0 "/MACHINE=" $TOK
  ${If} ${Errors}
    StrCpy $TOK ""
  ${EndIf}
  ${If} $TOK != ""
    Return
  ${EndIf}
  ${If} ${Silent}
  ${AndIf} $UPD == "no"
    StrCpy $QUIET "yes"
  ${EndIf}
!if "${ARCH}" == "arm64"
  ${IfNot} ${IsNativeARM64}
    MessageBox MB_OK|MB_ICONSTOP "$(WRONG)" /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
!else
  ${If} ${IsNativeARM64}
    MessageBox MB_YESNO|MB_ICONQUESTION "$(BETTER)" /SD IDYES IDYES +2
    Quit
  ${EndIf}
!endif
  ReadRegStr $MACH HKLM "${KEY}" "InstallLocation"
  ${IfNot} ${FileExists} "$MACH\${EXE}"
    StrCpy $MACH ""
  ${EndIf}
  ReadRegStr $MINE HKCU "${KEY}" "InstallLocation"
  ${IfNot} ${FileExists} "$MINE\${EXE}"
    StrCpy $MINE "$LOCALAPPDATA\Programs\Wolmuti Blacklist Monitor"
    ${IfNot} ${FileExists} "$MINE\${EXE}"
      StrCpy $MINE ""
    ${EndIf}
  ${EndIf}
  StrCpy $MODE "all"
  ReadEnvStr $1 "WBM_NOASK" ; nelle prove: all oppure me
  ${If} $1 != ""
    StrCpy $QUIET "yes"
  ${EndIf}
  ${If} $MACH != ""
    Return
  ${EndIf}
  ${If} $1 != ""
    StrCpy $MODE $1
  ${ElseIf} ${Silent}
    ${If} $UPD == "no"
      UserInfo::GetAccountType
      Pop $1
      ${If} $1 != "Admin"
        StrCpy $MODE "me"
      ${EndIf}
    ${Else}
      ; aggiornamento di una copia per il solo utente: si propone una volta di spostarla
      ReadRegDWORD $1 HKCU "${KEY}" "SoloPerMe"
      ${If} $1 == 1
        StrCpy $MODE "me"
      ${Else}
        MessageBox MB_YESNO|MB_ICONQUESTION "$(MOVE)" IDYES +2
        StrCpy $MODE "me"
      ${EndIf}
    ${EndIf}
  ${EndIf}
FunctionEnd

Function ChoicePage
  ${If} $MACH != ""
    Abort
  ${EndIf}
  !insertmacro MUI_HEADER_TEXT "$(C_T)" "$(C_S)"
  nsDialogs::Create 1018
  Pop $0
  ${NSD_CreateRadioButton} 0 4u 100% 12u "$(C_ALL)"
  Pop $RALL
  ${NSD_CreateLabel} 12u 18u 95% 28u "$(C_ALLX)"
  Pop $0
  ${NSD_CreateRadioButton} 0 52u 100% 12u "$(C_ME)"
  Pop $RME
  ${NSD_CreateLabel} 12u 66u 95% 24u "$(C_MEX)"
  Pop $0
  ${If} $MINE != ""
    ${NSD_CreateLabel} 0 96u 100% 32u "$(C_OLD)"
    Pop $0
  ${EndIf}
  ${If} $MODE == "me"
    ${NSD_Check} $RME
  ${Else}
    ${NSD_Check} $RALL
  ${EndIf}
  nsDialogs::Show
FunctionEnd
Function ChoiceDone
  ${NSD_GetState} $RME $0
  StrCpy $MODE "all"
  ${If} $0 == ${BST_CHECKED}
    StrCpy $MODE "me"
  ${EndIf}
FunctionEnd

; Copia i file in $INSTDIR e controlla che il programma parta. Se qualcosa non va torna la versione di prima.
Function PutFiles
  StrCpy $OK ""
  SetOutPath "$INSTDIR"
  Delete "$INSTDIR\*.old"
  Rename "$INSTDIR\${EXE}" "$INSTDIR\${EXE}.old"
  Rename "$INSTDIR\wbm.exe" "$INSTDIR\wbm.exe.old"
  ClearErrors
  SetOverwrite try
  File "${SRC}\${EXE}"
  File "${SRC}\wbm.exe"
  ${IfNot} ${Errors}
    nsExec::ExecToStack '"$INSTDIR\wbm.exe" -version'
    Pop $0
    Pop $1
    ${If} $0 == 0
      StrCpy $OK "yes"
    ${EndIf}
  ${EndIf}
  ${If} $OK == ""
    Delete "$INSTDIR\${EXE}"
    Delete "$INSTDIR\wbm.exe"
    Rename "$INSTDIR\${EXE}.old" "$INSTDIR\${EXE}"
    Rename "$INSTDIR\wbm.exe.old" "$INSTDIR\wbm.exe"
    RMDir "$INSTDIR"
    Return
  ${EndIf}
  Delete "$INSTDIR\*.old"
  Delete "$INSTDIR\Wolmuti-Blacklist-Monitor-*.pdf"
  File "${SRC}\LICENZA-LICENSE.txt"
  File "${SRC}\THIRD-PARTY.txt"
  File "${SRC}\Wolmuti-Blacklist-Monitor-*.pdf"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  ; SHCTX e le cartelle del menu seguono SetShellVarContext: tutti oppure solo questo utente
  Delete "$SMPROGRAMS\${LINK}"
  CreateDirectory "$SMPROGRAMS\${GROUP}"
  CreateShortcut "$SMPROGRAMS\${GROUP}\${LINK}" "$INSTDIR\${EXE}"
  ${If} $UPD == "no"
  ${OrIf} ${FileExists} "$DESKTOP\${LINK}"
    CreateShortcut "$DESKTOP\${LINK}" "$INSTDIR\${EXE}"
  ${EndIf}
  WriteRegStr SHCTX "${KEY}" "DisplayName" "Wolmuti Blacklist Monitor BETA"
  WriteRegStr SHCTX "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr SHCTX "${KEY}" "Publisher" "wolmuti"
  WriteRegStr SHCTX "${KEY}" "URLInfoAbout" "https://wolmuti.com"
  WriteRegStr SHCTX "${KEY}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr SHCTX "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr SHCTX "${KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr SHCTX "${KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD SHCTX "${KEY}" "NoModify" 1
  WriteRegDWORD SHCTX "${KEY}" "NoRepair" 1
FunctionEnd

; Con il permesso di amministratore: solo la copia per tutti, niente che riguardi un utente.
Function InstallMachine
  SetShellVarContext all
  UserInfo::GetAccountType
  Pop $0
  ${If} $0 != "Admin"
    SetErrorLevel 5
    Quit
  ${EndIf}
  Call WaitClose
  Call PutFiles
  ${If} $OK == ""
    SetErrorLevel 4
    Quit
  ${EndIf}
  ; copie di altri utenti: si dicono e non si toccano
  StrCpy $3 "|"
  ReadEnvStr $4 "PUBLIC"
  FindFirst $0 $1 "$4\..\*.*"
  ${DoWhile} $1 != ""
    ${If} ${FileExists} "$4\..\$1\AppData\Local\Programs\Wolmuti Blacklist Monitor\${EXE}"
      StrCpy $3 "$3$1|"
    ${EndIf}
    FindNext $0 $1
  ${Loop}
  FindClose $0
  WriteRegStr HKLM "${KEY}" "AltreCopie" "$3"
  WriteRegStr HKLM "${KEY}" "Esito" "$TOK"
FunctionEnd

Function StartAgain
  ${If} $UPD == "yes"
    Exec '"$INSTDIR\${EXE}" -after-update'
  ${EndIf}
FunctionEnd
Function Failed
  MessageBox MB_OK|MB_ICONSTOP "$(FAILED)" /SD IDOK
  Call StartAgain
  SetErrorLevel 4
  Quit
FunctionEnd

Function InstallMe
  SetShellVarContext current
  StrCpy $INSTDIR "$LOCALAPPDATA\Programs\Wolmuti Blacklist Monitor"
  ${If} $MINE != ""
    StrCpy $INSTDIR $MINE
  ${EndIf}
  Call WaitClose
  Call PutFiles
  ${If} $OK == ""
    Call Failed
  ${EndIf}
  WriteRegDWORD HKCU "${KEY}" "SoloPerMe" 1
FunctionEnd

; La copia per tutti funziona: si toglie quella di questo utente. I dati stanno altrove e non si toccano.
Function DropMine
  ReadRegStr $1 HKCU "${RUNKEY}" "WolmutiBlacklistMonitor"
  StrLen $2 $MINE
  StrCpy $3 $1 $2 1
  ${If} $3 == $MINE
    WriteRegStr HKCU "${RUNKEY}" "WolmutiBlacklistMonitor" '"$INSTDIR\${EXE}" -background'
  ${EndIf}
  ${If} ${FileExists} "$DESKTOP\${LINK}"
    Delete "$DESKTOP\${LINK}"
    ${If} $UPD == "yes"
      CreateShortcut "$DESKTOP\${LINK}" "$INSTDIR\${EXE}"
    ${EndIf}
  ${EndIf}
  !insertmacro REMOVELINKS
  SetOutPath "$TEMP"
  !insertmacro REMOVEFILES $MINE
  DeleteRegKey HKCU "${KEY}"
FunctionEnd

Function InstallAll
  ${If} $MINE != ""
    StrCpy $INSTDIR $MINE
    Call WaitClose
  ${EndIf}
  StrCpy $INSTDIR "$PROGRAMFILES64\Wolmuti Blacklist Monitor"
  ${If} $MACH != ""
    StrCpy $INSTDIR $MACH
  ${EndIf}
  System::Call 'kernel32::GetTickCount()i.r5'
  StrCpy $5 "t$5"
  StrCpy $6 "/S /MACHINE=$5"
  ${If} $UPD == "yes"
    StrCpy $6 "/UPDATE $6"
  ${EndIf}
  ${If} $QUIET == "yes"
    StrCpy $6 "/NOASK $6"
  ${EndIf}
  ClearErrors
  ExecShellWait "runas" "$EXEPATH" "$6"
  ${If} ${Errors} ; permesso negato
    ${If} $MACH != ""
      MessageBox MB_OK|MB_ICONEXCLAMATION "$(NOADM)" /SD IDOK
      Call StartAgain
      SetErrorLevel 5
      Quit
    ${EndIf}
    MessageBox MB_YESNO|MB_ICONQUESTION "$(ONLYME)" /SD IDYES IDYES mine
    SetErrorLevel 5
    Quit
    mine:
    Call InstallMe
    Return
  ${EndIf}
  ReadRegStr $1 HKLM "${KEY}" "Esito"
  ${If} $1 != $5
    ${If} $MACH == ""
    ${AndIf} $MINE != ""
      StrCpy $INSTDIR $MINE
    ${EndIf}
    Call Failed
  ${EndIf}
  ${If} $MINE != ""
    Call DropMine
  ${EndIf}
  ; gli altri utenti, senza quello che sta usando l'installer
  ReadRegStr $1 HKLM "${KEY}" "AltreCopie"
  ${GetFileName} $PROFILE $2
  ${WordReplace} "$1" "|$2|" "|" "+" $1
  ${If} $1 != "|"
  ${AndIf} $1 != ""
    ${WordReplace} "$1" "|" " " "+" $1
    MessageBox MB_OK|MB_ICONINFORMATION "$(OTHERS)$1" /SD IDOK
  ${EndIf}
FunctionEnd

Section
  ${If} $TOK != ""
    Call InstallMachine
    Return
  ${EndIf}
  ${If} $MODE == "me"
    Call InstallMe
  ${Else}
    Call InstallAll
  ${EndIf}
  Call StartAgain
SectionEnd

Function un.onInit
  SetRegView 64
  SetShellVarContext current
  StrCpy $UPD "no"
  StrCpy $QUIET "no"
  StrCpy $TOK ""
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/NOASK" $1
  ${IfNot} ${Errors}
    StrCpy $QUIET "yes"
  ${EndIf}
  ClearErrors
  ${GetOptions} $0 "/MACHINE" $1
  ${IfNot} ${Errors}
    StrCpy $TOK "yes"
  ${ElseIf} ${Silent}
    StrCpy $QUIET "yes"
  ${EndIf}
  StrCpy $MODE "me"
  ReadRegStr $1 HKLM "${KEY}" "InstallLocation"
  ${If} $1 == $INSTDIR
    StrCpy $MODE "all"
  ${EndIf}
FunctionEnd
Function un.Machine
  SetShellVarContext all
  Call un.WaitClose
  !insertmacro REMOVELINKS
  Delete "$DESKTOP\${LINK}"
  DeleteRegKey HKLM "${KEY}"
  !insertmacro REMOVEFILES $INSTDIR
FunctionEnd
Section "Uninstall"
  ${If} $TOK != ""
    Call un.Machine
    Return
  ${EndIf}
  ${If} $MODE == "all"
    StrCpy $1 "/S /MACHINE"
    ${If} $QUIET == "yes"
      StrCpy $1 "/NOASK $1"
    ${EndIf}
    ClearErrors
    ExecShellWait "runas" "$INSTDIR\uninstall.exe" "$1"
    ${If} ${Errors}
      MessageBox MB_OK|MB_ICONEXCLAMATION "$(NOADM)" /SD IDOK
      SetErrorLevel 5
      Quit
    ${EndIf}
    ; quel programma si copia altrove e continua: si guarda quando ha finito
    StrCpy $0 0
    ${DoWhile} ${FileExists} "$INSTDIR\uninstall.exe"
      Sleep 500
      IntOp $0 $0 + 1
      ${If} $0 > 240
        SetErrorLevel 4
        Quit
      ${EndIf}
    ${Loop}
  ${Else}
    Call un.WaitClose
    !insertmacro REMOVEFILES $INSTDIR
    !insertmacro REMOVELINKS
    DeleteRegKey HKCU "${KEY}"
  ${EndIf}
  Delete "$DESKTOP\${LINK}"
  ReadRegStr $1 HKCU "${RUNKEY}" "WolmutiBlacklistMonitor"
  StrLen $2 $INSTDIR
  StrCpy $3 $1 $2 1
  ${If} $3 == $INSTDIR
    DeleteRegValue HKCU "${RUNKEY}" "WolmutiBlacklistMonitor"
  ${EndIf}
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(KEEP)" /SD IDNO IDNO done
  RMDir /r "$LOCALAPPDATA\Wolmuti Blacklist Monitor"
  done:
SectionEnd
