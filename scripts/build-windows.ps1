# Сборка окна, папки приложения и установщика. Запускать на Windows
# из PowerShell в корне репозитория. Ядро, go-ios и iTunes скрипт берёт сам.
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
& (Join-Path $Root 'scripts\fetch-windows-prereqs.ps1')
& (Join-Path $Root 'scripts\build-store-tools.ps1')
Set-Location (Join-Path $Root "app")

flutter build windows --release --target lib/installer_main.dart
if ($LASTEXITCODE -ne 0) { throw "installer flutter failed" }
$Ui = Join-Path $Root "dist\naga-setup-ui"
if (Test-Path $Ui) { Remove-Item -Recurse -Force $Ui }
Copy-Item -Recurse -Force (Join-Path $Root "app\build\windows\x64\runner\Release") $Ui
Move-Item -Force (Join-Path $Ui "naga-reapp.exe") (Join-Path $Ui "naga-setup.exe")
$Zip = Join-Path $Root "dist\naga-setup-ui.zip"
if (Test-Path $Zip) { Remove-Item -Force $Zip }
Compress-Archive -Path (Join-Path $Ui "*") -DestinationPath $Zip -CompressionLevel Fastest

flutter build windows --release --target lib/main.dart
if ($LASTEXITCODE -ne 0) { throw "app flutter failed" }
Set-Location $Root
& (Join-Path $Root "scripts\assemble-windows.ps1")
$Iscc = @(
  "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
  "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $Iscc) { throw "нет ISCC.exe — поставьте Inno Setup 6" }
& $Iscc (Join-Path $Root "packaging\naga-reapp.iss")
Write-Output "установщик: $(Join-Path $Root 'dist\NagaReappSetup.exe')"
