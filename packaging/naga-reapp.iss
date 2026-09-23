; Сборка: на Windows, из корня репозитория, после scripts\assemble-windows.ps1
;   "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" packaging\naga-reapp.iss

#define MyAppName "Naga Reapp"
#define MyAppVersion "0.1.0"
#define MyAppExe "naga-reapp.exe"

[Setup]
AppId={{7C3A9E2B-4F18-4C6A-9B21-6E8D0A1F4C77}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
DefaultDirName={autopf}\Naga Reapp
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
OutputDir=..\dist
OutputBaseFilename=NagaReappSetup
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayIcon={app}\{#MyAppExe}
WizardStyle=modern
AlwaysRestart=yes

[Files]
Source: "..\dist\naga-reapp-windows\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\vendor\windows-dist\iTunes64Setup.exe"; DestDir: "{tmp}"; Flags: deleteafterinstall
Source: "install-apple-stack.ps1"; DestDir: "{tmp}"; Flags: deleteafterinstall
Source: "defender.ps1"; Flags: dontcopy

[Icons]
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExe}"

[Run]
Filename: "powershell.exe"; Parameters: "-NoProfile -ExecutionPolicy Bypass -File ""{tmp}\install-apple-stack.ps1"" ""{tmp}\iTunes64Setup.exe"""; StatusMsg: "Стек Apple USB"; Flags: waituntilterminated

[Code]
procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
begin
  if CurStep = ssInstall then
  begin
    ForceDirectories(ExpandConstant('{app}'));
    ExtractTemporaryFile('defender.ps1');
    Exec('powershell.exe',
      '-NoProfile -ExecutionPolicy Bypass -File "' + ExpandConstant('{tmp}\defender.ps1') + '" add "' + ExpandConstant('{app}') + '"',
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
      '-NoProfile -ExecutionPolicy Bypass -Command "try { Remove-MpPreference -ExclusionPath ''' + ExpandConstant('{app}') + ''' } catch {}"',
      '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  end;
end;
