$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$web = Join-Path $root "web"
$embedded = Join-Path $root "internal\frontend\dist"
$output = Join-Path $root "bin\zero-devops-shell.exe"

Push-Location $web
try {
    if (Test-Path "package-lock.json") {
        npm ci
    } else {
        npm install
    }
    npm run build
} finally {
    Pop-Location
}

$resolvedRoot = (Resolve-Path $root).Path
if (Test-Path $embedded) {
    $resolvedEmbedded = (Resolve-Path $embedded).Path
    if (-not $resolvedEmbedded.StartsWith($resolvedRoot, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Refusing to replace embedded assets outside the workspace."
    }
    Remove-Item -LiteralPath $resolvedEmbedded -Recurse -Force
}
Copy-Item -LiteralPath (Join-Path $web "dist") -Destination $embedded -Recurse

Push-Location $root
try {
    go test ./...
    New-Item -ItemType Directory -Force -Path (Join-Path $root "bin") | Out-Null
    go build -trimpath -ldflags="-s -w -H=windowsgui" -o $output ./cmd/server
} finally {
    Pop-Location
}

$artifact = Get-Item $output
Write-Host "Built standalone executable:"
Write-Host "$($artifact.FullName) ($([Math]::Round($artifact.Length / 1MB, 2)) MB)"
