# Кладёт в дерево то, без чего установщик Windows не соберётся.
# Ядро собирается из исходников. go-ios 1.3.2 и официальный iTunes
# в git не лежат: iTunes больше 100 МБ, GitHub такой файл не примет.
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)

function Get-Sha256([string]$Path) {
  return (Get-FileHash -Algorithm SHA256 -Path $Path).Hash.ToLowerInvariant()
}

function Save-Url([string]$Url, [string]$Dest) {
  $dir = Split-Path -Parent $Dest
  if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
  Invoke-WebRequest -Uri $Url -OutFile $Dest -UseBasicParsing
}

$Dist = Join-Path $Root "dist"
if (-not (Test-Path $Dist)) { New-Item -ItemType Directory -Force -Path $Dist | Out-Null }
$Core = Join-Path $Dist "naga-core.exe"
Push-Location (Join-Path $Root "core")
$PreviousCgo = $env:CGO_ENABLED
try {
  $env:CGO_ENABLED = "0"
  & go build -trimpath -o $Core .\cmd\naga-core
  if ($LASTEXITCODE -ne 0) { throw "сборка naga-core.exe не удалась" }
} finally {
  $env:CGO_ENABLED = $PreviousCgo
  Pop-Location
}

$IosSha = "c99b04f1d615fa716637efae457d5c554f32259f9d249375de0086e3cc1a1df5"
$Ios = Join-Path $Root "tools\windows\bin\ios.exe"
if (-not (Test-Path $Ios) -or (Get-Sha256 $Ios) -ne $IosSha) {
  $Zip = Join-Path $env:TEMP "naga-go-ios-win.zip"
  $Unpack = Join-Path $env:TEMP "naga-go-ios-win"
  Save-Url "https://github.com/danielpaulus/go-ios/releases/download/v1.3.2/go-ios-win.zip" $Zip
  if (Test-Path $Unpack) { Remove-Item -Recurse -Force $Unpack }
  New-Item -ItemType Directory -Force -Path $Unpack | Out-Null
  & tar -xf $Zip -C $Unpack
  if ($LASTEXITCODE -ne 0) { throw "не распаковался go-ios-win.zip" }
  $Extracted = Join-Path $Unpack "ios.exe"
  if ((Get-Sha256 $Extracted) -ne $IosSha) { throw "ios.exe не совпал с go-ios 1.3.2" }
  $Bin = Split-Path -Parent $Ios
  if (-not (Test-Path $Bin)) { New-Item -ItemType Directory -Force -Path $Bin | Out-Null }
  Copy-Item -Force $Extracted $Ios
}

$Itunes = Join-Path $Root "vendor\windows-dist\iTunes64Setup.exe"
function Test-PeInstaller([string]$Path) {
  if (-not (Test-Path $Path)) { return $false }
  if ((Get-Item $Path).Length -le 100MB) { return $false }
  $stream = [System.IO.File]::OpenRead($Path)
  try {
    $b0 = $stream.ReadByte()
    $b1 = $stream.ReadByte()
  } finally {
    $stream.Close()
  }
  return ($b0 -eq 0x4D) -and ($b1 -eq 0x5A)
}

if (-not (Test-PeInstaller $Itunes)) {
  Save-Url "https://www.apple.com/itunes/download/win64" $Itunes
  if (-not (Test-PeInstaller $Itunes)) {
    throw "скачанный iTunes64Setup.exe не похож на официальный установщик"
  }
}

Write-Output "заготовки Windows: $Core"
