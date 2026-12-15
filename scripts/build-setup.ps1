param(
    [Parameter(Mandatory)][ValidatePattern('^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$')][string]$Version,
    [string]$MakeNSIS
)
$ErrorActionPreference = 'Stop'
if (!$MakeNSIS) { $MakeNSIS = Join-Path $PSScriptRoot '..\tmp\nsis\makensis.exe' }
if (!(Test-Path -LiteralPath $MakeNSIS)) {
    $MakeNSIS = (Get-Command makensis.exe -CommandType Application).Source
}
& "$PSScriptRoot\build-exe.ps1" -Version $Version
if ($LASTEXITCODE -ne 0) { throw 'Application build failed.' }
& $MakeNSIS /V2 "/DVERSION=$($Version.Substring(1))" "$PSScriptRoot\setup.nsi"
if ($LASTEXITCODE -ne 0) { throw 'Setup build failed.' }
Get-FileHash "$PSScriptRoot\..\bin\ToolJelly-Setup-$Version.exe"
