# Сборка окна, папки приложения и установщика. Запускать на Windows
# из PowerShell, в корне репозитория уже лежит dist\naga-core.exe.
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location (Join-Path $Root "app")
flutter build windows --release
Set-Location $Root
& (Join-Path $Root "scripts\assemble-windows.ps1")
$Iscc = @(
  "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
  "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $Iscc) { throw "нет ISCC.exe — поставьте Inno Setup 6" }
& $Iscc (Join-Path $Root "packaging\naga-reapp.iss")
Write-Output "установщик: $(Join-Path $Root 'dist\NagaReappSetup.exe')"
