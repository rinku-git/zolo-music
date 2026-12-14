# Valida y empaqueta el canal Zolo para sideload en Roku.
#
# Uso (Windows, PowerShell 5.1+):
#   powershell -ExecutionPolicy Bypass -File .\roku\tools\package.ps1
#
# Requiere Node 20+ y npx. Genera roku/out/zolo-roku.zip.

param(
    [string]$OutFile = (Join-Path $PSScriptRoot '..\out\zolo-roku.zip')
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$outDir = Split-Path $OutFile -Parent
if (-not (Test-Path $outDir)) {
    New-Item -ItemType Directory -Path $outDir | Out-Null
}

Write-Host "Validando y empaquetando Zolo desde $root"
npx --yes brighterscript@latest --no-project --root-dir $root `
    --files "manifest" "components/**/*" "source/**/*" "images/**/*" `
    --copy-to-staging false --out-file $OutFile --diagnostic-level warn

if ($LASTEXITCODE -ne 0) {
    throw "BrighterScript reportó errores; no se generó el paquete."
}

Write-Host "Paquete listo: $OutFile"
