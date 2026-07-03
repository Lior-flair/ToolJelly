$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$web = Join-Path $root "web"
$viteLog = Join-Path $root "tmp\vite-dev.log"
$viteErrorLog = Join-Path $root "tmp\vite-dev-error.log"

New-Item -ItemType Directory -Force -Path (Join-Path $root "tmp") | Out-Null

Push-Location $web
try {
    if (-not (Test-Path "node_modules")) {
        npm install
    }
} finally {
    Pop-Location
}

$env:ZDS_UI_URL = "http://127.0.0.1:5173"
$env:ZDS_DATA_DIR = Join-Path $root "data-dev"
$env:GIN_MODE = "debug"

$vite = Start-Process -FilePath "npm.cmd" `
    -ArgumentList @("run", "dev", "--", "--host", "127.0.0.1") `
    -WorkingDirectory $web `
    -WindowStyle Hidden `
    -RedirectStandardOutput $viteLog `
    -RedirectStandardError $viteErrorLog `
    -PassThru

Write-Host "Vue HMR: http://127.0.0.1:5173"
Write-Host "Vite log: $viteLog"
Write-Host "Starting Go watcher. Press Ctrl+C to stop."

try {
    $viteReady = $false
    for ($attempt = 0; $attempt -lt 60; $attempt++) {
        if ($vite.HasExited) {
            throw "Vite exited during startup. See $viteErrorLog"
        }
        try {
            Invoke-WebRequest -UseBasicParsing "http://127.0.0.1:5173" -TimeoutSec 1 | Out-Null
            $viteReady = $true
            break
        } catch {
            Start-Sleep -Milliseconds 250
        }
    }
    if (-not $viteReady) {
        throw "Vite did not become ready. See $viteErrorLog"
    }
    Push-Location $root
    try {
        go run github.com/air-verse/air@v1.61.7 -c .air.toml
    } finally {
        Pop-Location
    }
} finally {
    if ($vite -and -not $vite.HasExited) {
        Stop-Process -Id $vite.Id
    }
}
