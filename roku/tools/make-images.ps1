# Genera las imágenes de marca del canal Zolo a partir de logo.png.
#
# Uso (Windows, PowerShell 5.1+):
#   powershell -ExecutionPolicy Bypass -File .\roku\tools\make-images.ps1
#
# Requiere .NET System.Drawing (incluido en Windows). Regenera todo en
# roku/images/ para que el branding sea reproducible.

param(
    [string]$LogoPath = (Join-Path $PSScriptRoot '..\..\logo.png'),
    [string]$OutDir = (Join-Path $PSScriptRoot '..\images')
)

Add-Type -AssemblyName System.Drawing

$script:Gold = [System.Drawing.Color]::FromArgb(255, 255, 215, 0)
$script:Ink = [System.Drawing.Color]::FromArgb(255, 10, 10, 10)
$script:Muted = [System.Drawing.Color]::FromArgb(255, 138, 138, 138)

if (-not (Test-Path $LogoPath)) {
    throw "No se encontró el logo en $LogoPath"
}
if (-not (Test-Path $OutDir)) {
    New-Item -ItemType Directory -Path $OutDir | Out-Null
}

$logo = [System.Drawing.Image]::FromFile((Resolve-Path $LogoPath))

function New-Canvas([int]$width, [int]$height) {
    $bmp = New-Object System.Drawing.Bitmap($width, $height)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
    $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
    $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
    $g.TextRenderingHint = [System.Drawing.Text.TextRenderingHint]::AntiAliasGridFit
    $g.Clear($script:Ink)
    return @{ Bitmap = $bmp; Graphics = $g }
}

function New-TransparentCanvas([int]$width, [int]$height) {
    $bmp = New-Object System.Drawing.Bitmap($width, $height)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
    $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
    $g.Clear([System.Drawing.Color]::Transparent)
    return @{ Bitmap = $bmp; Graphics = $g }
}

function Draw-Logo($g, [int]$x, [int]$y, [int]$width) {
    $height = [int]($width * $logo.Height / $logo.Width)
    $dest = New-Object System.Drawing.Rectangle($x, $y, $width, $height)
    $g.DrawImage($logo, $dest)
    return $height
}

function Draw-CenteredLogo($g, [int]$canvasWidth, [int]$canvasHeight, [int]$logoWidth, [int]$offsetY = 0) {
    $height = [int]($logoWidth * $logo.Height / $logo.Width)
    $x = [int](($canvasWidth - $logoWidth) / 2)
    $y = [int](($canvasHeight - $height) / 2) + $offsetY
    Draw-Logo $g $x $y $logoWidth | Out-Null
}

function Draw-CenteredText($g, [string]$text, [int]$canvasWidth, [int]$y, [int]$size, $color) {
    $font = New-Object System.Drawing.Font('Segoe UI', $size, [System.Drawing.FontStyle]::Regular, [System.Drawing.GraphicsUnit]::Pixel)
    $brush = New-Object System.Drawing.SolidBrush($color)
    $format = New-Object System.Drawing.StringFormat
    $format.Alignment = [System.Drawing.StringAlignment]::Center
    $g.DrawString($text, $font, $brush, (New-Object System.Drawing.RectangleF(0, $y, $canvasWidth, 80)), $format)
    $font.Dispose()
    $brush.Dispose()
    $format.Dispose()
}

function Save-Canvas($canvas, [string]$name) {
    $path = Join-Path $OutDir $name
    $canvas.Bitmap.Save($path, [System.Drawing.Imaging.ImageFormat]::Png)
    $canvas.Graphics.Dispose()
    $canvas.Bitmap.Dispose()
    Write-Host "ok  $name"
}

# Iconos/póster del canal en la pantalla de inicio de Roku.
$posterFhd = New-Canvas 540 405
Draw-CenteredLogo $posterFhd.Graphics 540 405 430
Save-Canvas $posterFhd 'channel-poster-fhd.png'

$posterHd = New-Canvas 290 218
Draw-CenteredLogo $posterHd.Graphics 290 218 232
Save-Canvas $posterHd 'channel-poster-hd.png'

# Splash de arranque. El wordmark se usa a escala cercana a su tamaño nativo
# para que no pierda nitidez.
$tagline = 'M' + [char]0x00DA + 'SICA PURA'
$splashFhd = New-Canvas 1920 1080
Draw-CenteredLogo $splashFhd.Graphics 1920 1080 560 -60
Draw-CenteredText $splashFhd.Graphics $tagline 1920 660 34 $script:Muted
Save-Canvas $splashFhd 'splash-fhd.png'

$splashHd = New-Canvas 1280 720
Draw-CenteredLogo $splashHd.Graphics 1280 720 360 -34
Draw-CenteredText $splashHd.Graphics $tagline 1280 432 24 $script:Muted
Save-Canvas $splashHd 'splash-hd.png'

# Fondo para la pantalla de login.
$loginFhd = New-Canvas 1920 1080
$gradient = New-Object System.Drawing.Drawing2D.LinearGradientBrush(
    (New-Object System.Drawing.Point(0, 0)),
    (New-Object System.Drawing.Point(0, 1080)),
    [System.Drawing.Color]::FromArgb(255, 26, 22, 8),
    [System.Drawing.Color]::FromArgb(255, 8, 8, 8))
$loginFhd.Graphics.FillRectangle($gradient, 0, 0, 1920, 1080)
$gradient.Dispose()
Save-Canvas $loginFhd 'login-bg-fhd.png'

# Portada de reemplazo para artistas y ediciones sin arte.
$placeholder = New-Canvas 400 400
$font = New-Object System.Drawing.Font('Segoe UI', 190, [System.Drawing.FontStyle]::Bold, [System.Drawing.GraphicsUnit]::Pixel)
$brush = New-Object System.Drawing.SolidBrush($script:Gold)
$format = New-Object System.Drawing.StringFormat
$format.Alignment = [System.Drawing.StringAlignment]::Center
$format.LineAlignment = [System.Drawing.StringAlignment]::Center
$placeholder.Graphics.DrawString('Z', $font, $brush, (New-Object System.Drawing.RectangleF(0, 0, 400, 400)), $format)
$font.Dispose()
$brush.Dispose()
$format.Dispose()
Save-Canvas $placeholder 'cover-placeholder.png'

# Fondos de foco de botones: oro para el botón enfocado y grafito para la
# huella cuando el grupo no tiene foco. Roku los estira al tamaño del botón.
$buttonFocus = New-Canvas 200 64
$buttonFocus.Graphics.Clear($script:Gold)
Save-Canvas $buttonFocus 'button-focus.png'

$buttonFootprint = New-Canvas 200 64
$buttonFootprint.Graphics.Clear([System.Drawing.Color]::FromArgb(255, 26, 26, 26))
Save-Canvas $buttonFootprint 'button-footprint.png'

# Marcos de foco para las rejillas y listas. Roku escala el PNG al tamaño del
# elemento; el interior queda transparente para no tapar la portada.
$artistFocus = New-TransparentCanvas 186 250
$artistPen = New-Object System.Drawing.Pen($script:Gold, 4)
$artistFocus.Graphics.DrawRectangle($artistPen, 2, 2, 181, 245)
$artistPen.Dispose()
Save-Canvas $artistFocus 'focus-grid.png'

$releaseFocus = New-TransparentCanvas 160 210
$releasePen = New-Object System.Drawing.Pen($script:Gold, 4)
$releaseFocus.Graphics.DrawRectangle($releasePen, 2, 2, 155, 205)
$releasePen.Dispose()
Save-Canvas $releaseFocus 'focus-release.png'

$trackFocus = New-TransparentCanvas 1120 56
$trackPen = New-Object System.Drawing.Pen($script:Gold, 3)
$trackFocus.Graphics.DrawRectangle($trackPen, 1, 1, 1117, 53)
$trackPen.Dispose()
Save-Canvas $trackFocus 'focus-track.png'

# Huella vacía: las rejillas no dibujan nada cuando no tienen foco.
$noFocus = New-TransparentCanvas 8 8
Save-Canvas $noFocus 'focus-none.png'

# Copia del wordmark para usarlo en la UI.
Copy-Item $LogoPath (Join-Path $OutDir 'logo.png') -Force
Write-Host 'ok  logo.png'

$logo.Dispose()
Write-Host 'Imágenes de Zolo listas.'
