# Fetch ipatool-rs 0.2.0 and build the authorization helper on Windows.
# 0.2.0 signs in through auth.itunes.apple.com. The August pin still posts to
# MZFinance authenticate, which Apple now answers with an HTML 404.
$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$IpatoolZipSha = '82b1ffe248bed3a5e09512baeb86f52deca23a5c18c5c9032c6e0889a1fef3e2'
$GoPin = 'b0fe32d8a1499c91969a490288cb32b30abd6072'
$GoSha = 'e100f3d5bb6324999b007a743e8bcefe165f9ba1cb479c175d3fd0d3e7ce4e6b'
$Work = Join-Path $Root ('tools\src\store-windows-' + [Guid]::NewGuid().ToString('N'))
$Bin = Join-Path $Root 'tools\windows\bin'
New-Item -ItemType Directory -Force -Path $Work, $Bin | Out-Null
function Expand-PinnedSource($Url, $Sha, $Destination) {
  New-Item -ItemType Directory -Force -Path $Destination | Out-Null
  $Archive = Join-Path $Work ([Guid]::NewGuid().ToString('N') + '.tar.gz')
  Invoke-WebRequest -Uri $Url -OutFile $Archive
  if ((Get-FileHash -Algorithm SHA256 $Archive).Hash.ToLowerInvariant() -ne $Sha) { throw 'source archive hash mismatch' }
  & tar -xzf $Archive -C $Destination --strip-components=1
  if ($LASTEXITCODE -ne 0) { throw 'source archive extraction failed' }
}
$Zip = Join-Path $Work 'ipatool-rs-windows.zip'
Invoke-WebRequest -Uri 'https://github.com/Kosthi/ipatool-rs/releases/download/v0.2.0/ipatool-rs-x86_64-pc-windows-msvc.zip' -OutFile $Zip
if ((Get-FileHash -Algorithm SHA256 $Zip).Hash.ToLowerInvariant() -ne $IpatoolZipSha) { throw 'ipatool 0.2.0 hash mismatch' }
$Unpack = Join-Path $Work 'ipatool'
New-Item -ItemType Directory -Force -Path $Unpack | Out-Null
& tar -xf $Zip -C $Unpack
if ($LASTEXITCODE -ne 0) { throw 'ipatool archive extraction failed' }
$Fetched = Get-ChildItem $Unpack -Recurse -Filter ipatool.exe | Select-Object -First 1
if (-not $Fetched) { throw 'ipatool.exe missing from 0.2.0 archive' }
Copy-Item -Force $Fetched.FullName (Join-Path $Bin 'ipatool.exe')
$Go = Join-Path $Work 'go'
Expand-PinnedSource "https://codeload.github.com/majd/ipatool/tar.gz/$GoPin" $GoSha $Go
$Command = Join-Path $Go 'cmd\naga-store-auth'
New-Item -ItemType Directory -Force -Path $Command | Out-Null
Copy-Item (Join-Path $Root 'tools\store-auth\main.go') (Join-Path $Command 'main.go')
Push-Location $Go
$PreviousCGO = $env:CGO_ENABLED
try {
  $env:CGO_ENABLED = '0'
  & go build -buildvcs=false -trimpath -o (Join-Path $Bin 'naga-store-auth.exe') ./cmd/naga-store-auth
  if ($LASTEXITCODE -ne 0) { throw 'download authorization helper build failed' }
} finally { $env:CGO_ENABLED = $PreviousCGO; Pop-Location }
Write-Output "store tools: $Bin"
