# Собирает папку dist\naga-reapp-windows из уже собранного Flutter Release
# и dist\naga-core.exe. Запускать на Windows из корня репозитория.
# naga-core.exe, ios.exe и iTunes64Setup.exe кладёт scripts\fetch-windows-prereqs.ps1.
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$Release = Join-Path $Root "app\build\windows\x64\runner\Release"
$Payload = Join-Path $Root "dist\naga-reapp-windows"
$Core = Join-Path $Root "dist\naga-core.exe"
if (-not (Test-Path (Join-Path $Release "naga-reapp.exe"))) {
  throw "нет $Release\naga-reapp.exe — сначала flutter build windows --release"
}
if (-not (Test-Path $Core)) {
  throw "нет dist\naga-core.exe — сначала scripts\fetch-windows-prereqs.ps1"
}
if (Test-Path $Payload) { Remove-Item -Recurse -Force $Payload }
New-Item -ItemType Directory -Path $Payload | Out-Null
Copy-Item -Recurse -Force (Join-Path $Release "*") $Payload
Copy-Item -Force $Core (Join-Path $Payload "naga-core.exe")
$Tools = Join-Path $Payload "tools\bin"
New-Item -ItemType Directory -Force -Path $Tools | Out-Null
Copy-Item -Force (Join-Path $Root "tools\windows\bin\ipatool.exe") (Join-Path $Tools "ipatool.exe")
Copy-Item -Force (Join-Path $Root "tools\windows\bin\naga-store-auth.exe") (Join-Path $Tools "naga-store-auth.exe")
Copy-Item -Force (Join-Path $Root "tools\windows\bin\ios.exe") (Join-Path $Tools "ios.exe")
Copy-Item -Force (Join-Path $Root "packaging\BETA-windows.txt") (Join-Path $Payload "BETA.txt")
Write-Output "папка: $Payload"
