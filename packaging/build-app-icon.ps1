# Builds app/windows/runner/resources/app_icon.ico from the transparent N mark.
# Run from repo root on Windows: powershell -File packaging\build-app-icon.ps1
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.Drawing

$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$Mark = Join-Path $Root "app\assets\brand\mark.png"
$OutIco = Join-Path $Root "app\windows\runner\resources\app_icon.ico"

$markBytes = [IO.File]::ReadAllBytes($Mark)
$markStream = New-Object IO.MemoryStream(,$markBytes)
$src = New-Object System.Drawing.Bitmap $markStream

function New-IconDib([System.Drawing.Bitmap]$Source, [int]$Size) {
  $dst = New-Object System.Drawing.Bitmap $Size, $Size, ([System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
  $g = [System.Drawing.Graphics]::FromImage($dst)
  $g.CompositingMode = [System.Drawing.Drawing2D.CompositingMode]::SourceCopy
  $g.Clear([System.Drawing.Color]::Transparent)
  $g.CompositingMode = [System.Drawing.Drawing2D.CompositingMode]::SourceOver
  $g.CompositingQuality = [System.Drawing.Drawing2D.CompositingQuality]::HighQuality
  $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
  $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
  $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
  $g.DrawImage($Source, 0, 0, $Size, $Size)
  $g.Dispose()
  $xorLen = $Size * $Size * 4
  $xor = New-Object byte[] $xorLen
  for ($y = 0; $y -lt $Size; $y++) {
    $srcY = $Size - 1 - $y
    for ($x = 0; $x -lt $Size; $x++) {
      $c = $dst.GetPixel($x, $srcY)
      $i = ($y * $Size + $x) * 4
      $xor[$i] = $c.B
      $xor[$i + 1] = $c.G
      $xor[$i + 2] = $c.R
      $xor[$i + 3] = $c.A
    }
  }
  $dst.Dispose()
  $maskStride = [int]([Math]::Ceiling($Size / 32.0) * 4)
  $mask = New-Object byte[] ($maskStride * $Size)
  $ms = New-Object IO.MemoryStream
  Write-U32 $ms 40
  Write-U32 $ms ([uint32]$Size)
  Write-U32 $ms ([uint32]($Size * 2))
  Write-U16 $ms 1
  Write-U16 $ms 32
  Write-U32 $ms 0
  Write-U32 $ms ([uint32]($xorLen + $mask.Length))
  Write-U32 $ms 0
  Write-U32 $ms 0
  Write-U32 $ms 0
  Write-U32 $ms 0
  $ms.Write($xor, 0, $xor.Length)
  $ms.Write($mask, 0, $mask.Length)
  return $ms.ToArray()
}

function Write-U16([IO.Stream]$Stream, [int]$Value) {
  $Stream.WriteByte($Value -band 0xFF)
  $Stream.WriteByte(($Value -shr 8) -band 0xFF)
}
function Write-U32([IO.Stream]$Stream, [uint32]$Value) {
  $Stream.WriteByte([byte]($Value -band 0xFF))
  $Stream.WriteByte([byte](($Value -shr 8) -band 0xFF))
  $Stream.WriteByte([byte](($Value -shr 16) -band 0xFF))
  $Stream.WriteByte([byte](($Value -shr 24) -band 0xFF))
}

$sizes = @(16, 24, 32, 48, 64, 128, 256)
$images = New-Object "System.Collections.Generic.List[byte[]]"
foreach ($s in $sizes) {
  $images.Add((New-IconDib $src $s))
}
$src.Dispose()
$markStream.Dispose()

$ms = New-Object IO.MemoryStream
Write-U16 $ms 0
Write-U16 $ms 1
Write-U16 $ms $images.Count
$offset = 6 + (16 * $images.Count)
for ($i = 0; $i -lt $images.Count; $i++) {
  $dim = $sizes[$i]
  $w = if ($dim -ge 256) { 0 } else { $dim }
  $ms.WriteByte([byte]$w)
  $ms.WriteByte([byte]$w)
  $ms.WriteByte(0)
  $ms.WriteByte(0)
  Write-U16 $ms 1
  Write-U16 $ms 32
  Write-U32 $ms ([uint32]$images[$i].Length)
  Write-U32 $ms ([uint32]$offset)
  $offset += $images[$i].Length
}
for ($i = 0; $i -lt $images.Count; $i++) {
  $ms.Write($images[$i], 0, $images[$i].Length)
}
[IO.File]::WriteAllBytes($OutIco, $ms.ToArray())
$ms.Dispose()
Write-Output "wrote $OutIco ($((Get-Item $OutIco).Length) bytes)"
