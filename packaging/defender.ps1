param(
  [Parameter(Mandatory = $true)][ValidateSet("add", "remove")][string]$Action,
  [Parameter(Mandatory = $true)][string]$Path
)
try {
  if ($Action -eq "add") { Add-MpPreference -ExclusionPath $Path }
  else { Remove-MpPreference -ExclusionPath $Path }
} catch {
  Write-Output "defender-skip"
}
