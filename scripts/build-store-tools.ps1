# Build patched ipatool and the authorization helper on Windows (Rust + Go).
$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$RustPin = '06a0ae46e0b7600fcbd8a904a87b38eb9c74562f'
$RustSha = 'e52bd3a2ed1a930659fe752e82dcfaf433e4fb5d3d3a849c5a90376e0edc0a24'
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
$Rust = Join-Path $Work 'rust'
Expand-PinnedSource "https://codeload.github.com/Kosthi/ipatool-rs/tar.gz/$RustPin" $RustSha $Rust
Push-Location $Rust
try {
  & git init -q
  if ($LASTEXITCODE -ne 0) { throw 'isolated source repository init failed' }
  & git apply --check (Join-Path $Root 'tools\patches\03-store-recovery.patch')
  if ($LASTEXITCODE -ne 0) { throw 'store patch validation failed' }
  & git apply (Join-Path $Root 'tools\patches\03-store-recovery.patch')
  if ($LASTEXITCODE -ne 0) { throw 'store patch failed' }
  & git apply --check (Join-Path $Root 'tools\patches\04-auth-transport.patch')
  if ($LASTEXITCODE -ne 0) { throw 'authentication transport patch validation failed' }
  & git apply (Join-Path $Root 'tools\patches\04-auth-transport.patch')
  if ($LASTEXITCODE -ne 0) { throw 'authentication transport patch failed' }
  Copy-Item (Join-Path $Root 'tools\store-recovery\recovery.rs') 'crates\ipatool-core\src\api\recovery.rs'
  & cargo build --locked --release
  if ($LASTEXITCODE -ne 0) { throw 'store CLI build failed' }
  Copy-Item -Force 'target\release\ipatool.exe' (Join-Path $Bin 'ipatool.exe')
} finally { Pop-Location }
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
