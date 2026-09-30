; Сборка: на Windows, из корня репозитория, после scripts\assemble-windows.ps1
;   "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" packaging\naga-reapp.iss

#define MyAppName "Naga Reapp"
#define MyAppVersion "0.2.1"
#define MyAppExe "naga-reapp.exe"

[Setup]
AppId={{7C3A9E2B-4F18-4C6A-9B21-6E8D0A1F4C77}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
DefaultDirName={autopf}\Naga Reapp
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
DisableWelcomePage=yes
DisableDirPage=yes
DisableReadyPage=yes
DisableFinishedPage=yes
OutputDir=..\dist
OutputBaseFilename=NagaReappSetup
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
SetupIconFile=..\app\windows\runner\resources\app_icon.ico
UninstallDisplayIcon={app}\naga-reapp.ico
WizardStyle=modern dynamic hidebevels
WizardBackColor=#EEF3F7
WizardImageFile=
AlwaysRestart=no

[Languages]
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"

[Files]
Source: "..\dist\naga-reapp-windows\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\app\windows\runner\resources\app_icon.ico"; DestDir: "{app}"; DestName: "naga-reapp.ico"; Flags: ignoreversion
Source: "..\dist\naga-setup-ui.zip"; DestDir: "{tmp}"; DestName: "naga-setup-ui.zip"; Flags: dontcopy
Source: "extract-setup-ui.ps1"; Flags: dontcopy
Source: "..\vendor\windows-dist\iTunes64Setup.exe"; DestDir: "{tmp}"; Flags: deleteafterinstall
Source: "install-apple-stack.ps1"; DestDir: "{tmp}"; Flags: deleteafterinstall
Source: "defender.ps1"; Flags: dontcopy

[Icons]
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExe}"; IconFilename: "{app}\naga-reapp.ico"

[Run]
Filename: "powershell.exe"; Parameters: "-NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -File ""{tmp}\install-apple-stack.ps1"" ""{tmp}\iTunes64Setup.exe"""; StatusMsg: "Стек Apple USB"; Flags: runhidden waituntilterminated

[Code]
function InitializeSetup(): Boolean;
var
  ResultCode: Integer;
  Zip: String;
  Dest: String;
  SetupUi: String;
begin
  if WizardSilent then
  begin
    Result := True;
    Exit;
  end;
  { UI lives in TEMP. Inno deletes its own tmp when this function returns False. }
  ExtractTemporaryFile('naga-setup-ui.zip');
  ExtractTemporaryFile('extract-setup-ui.ps1');
  Zip := ExpandConstant('{tmp}\naga-setup-ui.zip');
  Dest := ExpandConstant('{%TEMP}\naga-reapp-setup-ui');
  SetupUi := Dest + '\naga-setup.exe';
  Exec('powershell.exe',
    '-NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -File "' + ExpandConstant('{tmp}\extract-setup-ui.ps1') + '" -Zip "' + Zip + '" -Dest "' + Dest + '"',
    '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  if (ResultCode = 0) and FileExists(SetupUi) then
  begin
    Exec(SetupUi, '"' + ExpandConstant('{srcexe}') + '"', Dest, SW_SHOWNORMAL, ewNoWait, ResultCode);
    Result := False;
    Exit;
  end;
  MsgBox('Не удалось открыть окно установки Naga Reapp.', mbError, MB_OK);
  Result := False;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
begin
  if CurStep = ssInstall then
  begin
    ForceDirectories(ExpandConstant('{app}'));
    ExtractTemporaryFile('defender.ps1');
    Exec('powershell.exe',
      '-NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -File "' + ExpandConstant('{tmp}\defender.ps1') + '" add "' + ExpandConstant('{app}') + '"',
      '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  ResultCode: Integer;
begin
  if CurUninstallStep = usUninstall then
  begin
    Exec('powershell.exe',
      '-NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -Command "try { Remove-MpPreference -ExclusionPath ''' + ExpandConstant('{app}') + ''' } catch {}"',
      '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  end;
end;
