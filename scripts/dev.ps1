$ErrorActionPreference = "Stop"

# A terminal or IDE opened before dependency installation still has the old PATH.
# Keep its process-specific entries and add the latest registered tool paths.
$devPathEntries = @($env:Path -split ';')
foreach ($pathScope in @('User', 'Machine')) {
    $registeredPath = [Environment]::GetEnvironmentVariable('Path', $pathScope)
    if ($registeredPath) {
        $devPathEntries += [Environment]::ExpandEnvironmentVariables($registeredPath) -split ';'
    }
}
$env:Path = ($devPathEntries | Where-Object { $_ } | Select-Object -Unique) -join ';'

$root = Split-Path -Parent $PSScriptRoot
$web = Join-Path $root "web"
$viteLog = Join-Path $root "tmp\vite-dev.log"
$viteErrorLog = Join-Path $root "tmp\vite-dev-error.log"

New-Item -ItemType Directory -Force -Path (Join-Path $root "tmp") | Out-Null

function Get-FreeTcpPort {
    $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
    try {
        $listener.Start()
        return ([System.Net.IPEndPoint]$listener.LocalEndpoint).Port
    } finally {
        $listener.Stop()
    }
}

Push-Location $web
try {
    if (-not (Test-Path "node_modules")) {
        npm install
    }
} finally {
    Pop-Location
}

$uiPort = Get-FreeTcpPort
$env:ZDS_UI_URL = "http://127.0.0.1:$uiPort"
$env:ZDS_DATA_DIR = Join-Path $root "data-dev"
$apiPort = Get-FreeTcpPort
while ($apiPort -eq $uiPort) {
    $apiPort = Get-FreeTcpPort
}
$env:ZDS_ADDRESS = "127.0.0.1:$apiPort"
$env:ZDS_API_URL = "http://127.0.0.1:$apiPort"
$env:GIN_MODE = "debug"

$vite = Start-Process -FilePath "npm.cmd" `
    -ArgumentList @("run", "dev", "--", "--host", "127.0.0.1", "--port", "$uiPort", "--strictPort") `
    -WorkingDirectory $web `
    -WindowStyle Hidden `
    -RedirectStandardOutput $viteLog `
    -RedirectStandardError $viteErrorLog `
    -PassThru

Write-Host "Vue HMR: $env:ZDS_UI_URL"
Write-Host "Go API: $env:ZDS_API_URL"
Write-Host "Vite log: $viteLog"
Write-Host "Starting Go watcher. Press Ctrl+C to stop."

try {
    $viteReady = $false
    for ($attempt = 0; $attempt -lt 60; $attempt++) {
        if ($vite.HasExited) {
            throw "Vite exited during startup. See $viteErrorLog"
        }
        try {
            Invoke-WebRequest -UseBasicParsing $env:ZDS_UI_URL -TimeoutSec 1 | Out-Null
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
