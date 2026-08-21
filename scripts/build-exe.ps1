$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$web = Join-Path $root "web"
$embedded = Join-Path $root "internal\frontend\dist"
$output = Join-Path $root "bin\zero-devops-shell.exe"
$legacyOutput = Join-Path $root "bin\部署助手-nginx.exe"
$nodeVersion = "v22.20.0"
$nodeArchiveName = "node-$nodeVersion-win-x64.zip"
$nodeRuntime = Join-Path $root "internal\api\runtime\node-win-x64.zip"
$resourceScript = Join-Path $PSScriptRoot "generate-windows-resources.ps1"

function Invoke-Checked {
    param(
        [Parameter(Mandatory = $true)][scriptblock]$Command,
        [Parameter(Mandatory = $true)][string]$Description
    )
    & $Command
    if ($LASTEXITCODE -ne 0) {
        throw "$Description failed with exit code $LASTEXITCODE."
    }
}

if (-not (Test-Path $nodeRuntime)) {
    $nodeBaseUrl = "https://nodejs.org/dist/$nodeVersion"
    $downloadedArchive = Join-Path $env:TEMP $nodeArchiveName
    $checksums = Join-Path $env:TEMP "zero-devops-node-SHASUMS256.txt"
    Write-Host "Downloading official portable Node.js $nodeVersion..."
    Invoke-WebRequest -UseBasicParsing "$nodeBaseUrl/$nodeArchiveName" -OutFile $downloadedArchive
    Invoke-WebRequest -UseBasicParsing "$nodeBaseUrl/SHASUMS256.txt" -OutFile $checksums
    $checksumLine = Get-Content $checksums | Where-Object { $_ -match "\s+$([Regex]::Escape($nodeArchiveName))$" } | Select-Object -First 1
    if (-not $checksumLine) {
        throw "Could not find $nodeArchiveName in the official Node.js checksum manifest."
    }
    $expectedHash = ($checksumLine -split "\s+")[0].ToLowerInvariant()
    $actualHash = (Get-FileHash -Algorithm SHA256 $downloadedArchive).Hash.ToLowerInvariant()
    if ($actualHash -ne $expectedHash) {
        throw "Portable Node.js checksum verification failed."
    }
    Copy-Item -LiteralPath $downloadedArchive -Destination $nodeRuntime
    Remove-Item -LiteralPath $downloadedArchive, $checksums -Force
}

& $resourceScript

Push-Location $web
try {
    if (-not (Test-Path "node_modules\.bin\vue-tsc.cmd")) {
        if (Test-Path "package-lock.json") {
            Invoke-Checked { npm ci } "npm ci"
        } else {
            Invoke-Checked { npm install } "npm install"
        }
    }
    Invoke-Checked { npm run build } "Vue production build"
} finally {
    Pop-Location
}

New-Item -ItemType Directory -Force -Path $embedded | Out-Null
Copy-Item -Path (Join-Path $web "dist\*") -Destination $embedded -Recurse -Force

Push-Location $root
try {
    Invoke-Checked { go test ./... } "Go tests"
    New-Item -ItemType Directory -Force -Path (Join-Path $root "bin") | Out-Null
    Invoke-Checked { go build -trimpath -ldflags="-s -w -H=windowsgui" -o $output ./cmd/server } "Windows executable build"
	Copy-Item -LiteralPath $output -Destination $legacyOutput -Force
} finally {
    Pop-Location
}

$artifact = Get-Item $output
Write-Host "Built standalone executable:"
Write-Host "$($artifact.FullName) ($([Math]::Round($artifact.Length / 1MB, 2)) MB)"
Write-Host "Compatibility copy: $legacyOutput"
