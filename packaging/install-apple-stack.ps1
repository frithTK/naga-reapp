# Ставит стек Apple USB из iTunes64Setup.exe, если службы ещё нет,
# и всегда запускает Apple Mobile Device Service.
# Имена MSI берутся из распакованного установщика, не из этого скрипта.
$ErrorActionPreference = "Stop"
$Setup = $args[0]
if (-not $Setup -or -not (Test-Path $Setup)) {
  throw "нет iTunes64Setup.exe"
}

$Amps = @(
  "$env:CommonProgramFiles\Apple\Mobile Device Support\AppleMobileDeviceService.exe",
  "${env:CommonProgramFiles(x86)}\Apple\Mobile Device Support\AppleMobileDeviceService.exe",
  "${env:ProgramFiles(x86)}\Common Files\Apple\Mobile Device Support\AppleMobileDeviceService.exe"
) | Where-Object { $_ -and (Test-Path $_) }

if (-not $Amps) {
  $Dest = Join-Path $env:TEMP "naga-itunes-extract"
  if (Test-Path $Dest) { Remove-Item -Recurse -Force $Dest }
  New-Item -ItemType Directory -Path $Dest | Out-Null
  $proc = Start-Process -FilePath $Setup -ArgumentList "/extract", $Dest -Wait -PassThru -WindowStyle Hidden
  if ($proc.ExitCode -ne 0) { throw "extract завершился с кодом $($proc.ExitCode)" }
  $msis = Get-ChildItem -Path $Dest -Recurse -Filter *.msi
  if (-not $msis) { throw "в установщике iTunes не нашлось MSI" }
  $order = @(
    "AppleMobileDeviceSupport64.msi",
    "iTunes64.msi"
  )
  $picked = @()
  foreach ($name in $order) {
    $hit = $msis | Where-Object { $_.Name -eq $name } | Select-Object -First 1
    if ($hit) { $picked += $hit }
  }
  foreach ($msi in $msis) {
    if ($picked.FullName -notcontains $msi.FullName) { $picked += $msi }
  }
  foreach ($msi in $picked) {
    $install = Start-Process -FilePath "msiexec.exe" -ArgumentList "/i", "`"$($msi.FullName)`"", "/qn", "/norestart" -Wait -PassThru -WindowStyle Hidden
    if ($install.ExitCode -ne 0 -and $install.ExitCode -ne 3010) {
      throw "msiexec $($msi.Name) код $($install.ExitCode)"
    }
  }
}

$svc = Get-Service -ErrorAction SilentlyContinue | Where-Object { $_.Name -like "*Apple Mobile Device*" -or $_.DisplayName -like "*Apple Mobile Device*" } | Select-Object -First 1
if ($svc) {
  if ($svc.Status -ne "Running") { Start-Service -Name $svc.Name }
} else {
  throw "служба Apple Mobile Device Service не найдена"
}
Write-Output "apple-usb-ok"
