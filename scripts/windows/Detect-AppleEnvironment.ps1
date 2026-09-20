# Detect Apple USB / AMDS / competing software on Windows.
# Output: JSON to stdout. Run on the dual-boot install, not in a USB-forwarded VM.

$ErrorActionPreference = 'SilentlyContinue'

function Test-PathAny([string[]]$Paths) {
    foreach ($p in $Paths) {
        if ($p -and (Test-Path $p)) { return $p }
    }
    return $null
}

$findings = @()

$amds = Test-PathAny @(
    "$env:CommonProgramFiles\Apple\Mobile Device Support\AppleMobileDeviceService.exe",
    "${env:CommonProgramFiles(x86)}\Apple\Mobile Device Support\AppleMobileDeviceService.exe"
)
if (-not $amds) {
    $findings += @{ id = 'amds_missing'; severity = 'blocker'; title = 'AMDS не найден'; hint = 'iTunes или Apple Devices' }
} else {
    $svc = Get-Service -Name 'Apple Mobile Device Service','AppleMobileDeviceService' -ErrorAction SilentlyContinue
    if ($svc -and $svc.Status -ne 'Running') {
        $findings += @{ id = 'amds_stopped'; severity = 'blocker'; title = 'AMDS установлен, но остановлен'; detail = "$($svc.Name) $($svc.Status)" }
    } else {
        $findings += @{ id = 'amds_present'; severity = 'ok'; title = 'AMDS найден'; detail = $amds }
    }
}

$driver = Get-ChildItem "$env:SystemRoot\System32\DriverStore\FileRepository" -Directory -Filter 'usbaapl*' -ErrorAction SilentlyContinue
if (-not $driver) {
    $findings += @{
        id = 'mtp_instead_of_apple'
        severity = 'blocker'
        title = 'Нет Apple USB inf в DriverStore'
        hint = 'Симптом: iPhone спрашивает «Разрешить», а не «Доверять»'
    }
} else {
    $findings += @{ id = 'driverstore_present'; severity = 'ok'; title = 'usbaapl в DriverStore'; detail = $driver.FullName }
}

$itunes = Test-PathAny @("$env:ProgramFiles\iTunes\iTunes.exe", "${env:ProgramFiles(x86)}\iTunes\iTunes.exe")
$appleDevicesPkg = Get-AppxPackage -Name 'AppleInc.AppleDevices*' -ErrorAction SilentlyContinue
if ($itunes -and $appleDevicesPkg) {
    $findings += @{
        id = 'itunes_and_apple_devices'
        severity = 'blocker'
        title = 'Конфликт iTunes и Apple Devices'
        detail = "$itunes + $($appleDevicesPkg.Name)"
        hint = 'у конкурентов на это отдельная ошибка; оставить что-то одно'
    }
}

$apps = @{
    iMazing = @("$env:ProgramFiles\DigiDNA", "${env:ProgramFiles(x86)}\DigiDNA")
    '3uTools' = @("$env:ProgramFiles\3uTools", "${env:ProgramFiles(x86)}\3uTools")
    iTools = @("$env:ProgramFiles\iTools")
    AnyTrans = @("$env:ProgramFiles\iMobie")
    iCareFone = @("$env:ProgramFiles\Tenorshare")
    iExplorer = @("$env:ProgramFiles\Macroplant")
}
foreach ($name in $apps.Keys) {
    $hit = Test-PathAny $apps[$name]
    if ($hit) {
        $findings += @{ id = "competitor_$name"; severity = 'warn'; title = "Найден $name"; detail = $hit }
    }
}

$vpn = Get-VpnConnection -ErrorAction SilentlyContinue | Where-Object { $_.ConnectionStatus -eq 'Connected' }
if ($vpn) {
    $findings += @{ id = 'vpn_connected'; severity = 'warn'; title = 'Активен VPN'; detail = ($vpn.Name -join ',') }
}

[pscustomobject]@{
    generated_at = (Get-Date).ToString('o')
    findings = $findings
} | ConvertTo-Json -Depth 6
