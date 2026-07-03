$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot

Push-Location "$root\web"
try {
    npm install
    npm run build
    Remove-Item "$root\internal\frontend\dist" -Recurse -Force
    Copy-Item "$root\web\dist" "$root\internal\frontend\dist" -Recurse
} finally {
    Pop-Location
}

Push-Location $root
try {
    New-Item -ItemType Directory -Force -Path "$root\bin" | Out-Null
    go build -trimpath -ldflags="-s -w -H=windowsgui" -o "$root\bin\zero-devops-shell.exe" ./cmd/server
} finally {
    Pop-Location
}

Write-Host "Built bin\zero-devops-shell.exe"
