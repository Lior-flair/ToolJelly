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
if (-not $env:MISE_INSTALLS_DIR) {
    $miseInstallsDir = [Environment]::GetEnvironmentVariable('MISE_INSTALLS_DIR', 'User')
    if ($miseInstallsDir) {
        $env:MISE_INSTALLS_DIR = $miseInstallsDir
    }
}

$root = Split-Path -Parent $PSScriptRoot
$web = Join-Path $root "web"
$viteLog = Join-Path $root "tmp\vite-dev.log"
$viteErrorLog = Join-Path $root "tmp\vite-dev-error.log"

$npm = Get-Command npm -CommandType Application -ErrorAction SilentlyContinue
if (-not $npm) {
    throw "npm was not found. Activate an installed Node.js version or add Node.js to PATH."
}

$compilerBin = Join-Path $root "tmp\dev-toolchain\w64devkit\bin"
if (-not (Get-Command gcc -CommandType Application -ErrorAction SilentlyContinue) -and
    (Test-Path -LiteralPath (Join-Path $compilerBin "gcc.exe") -PathType Leaf)) {
    $env:Path = "$compilerBin;$env:Path"
}
$env:CGO_ENABLED = "1"

# Air also invokes go by name, so expose the resolved SDK to child processes.
$goExe = (Get-Command go.exe -CommandType Application -ErrorAction SilentlyContinue).Source
if (-not $goExe) {
    $goCandidates = @(
        if ($env:GOROOT) { Join-Path $env:GOROOT "bin\go.exe" }
        if ($env:MISE_INSTALLS_DIR) { Join-Path $env:MISE_INSTALLS_DIR "go\global\bin\go.exe" }
        "$env:LOCALAPPDATA\mise\shims\go.exe"
    )
    $goExe = $goCandidates | Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
}
if (-not $goExe) {
    throw "Go was not found. Check PATH, GOROOT or MISE_INSTALLS_DIR."
}
$goRoot = & $goExe env GOROOT
if ($LASTEXITCODE -ne 0 -or -not $goRoot) {
    throw "Could not resolve the Go SDK using $goExe."
}
$goBin = Join-Path $goRoot "bin"
$goExe = Join-Path $goBin "go.exe"
$env:Path = "$goBin;$env:Path"
& $goExe version
if ($LASTEXITCODE -ne 0) { throw "Go could not start from $goExe." }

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
        & $npm.Source install
        if ($LASTEXITCODE -ne 0) {
            throw "npm install failed with exit code $LASTEXITCODE."
        }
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

$vite = Start-Process -FilePath $npm.Source `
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
        & $goExe run github.com/air-verse/air@v1.61.7 -c .air.toml
    } finally {
        Pop-Location
    }
} finally {
    if ($vite -and -not $vite.HasExited) {
        Stop-Process -Id $vite.Id
    }
}
