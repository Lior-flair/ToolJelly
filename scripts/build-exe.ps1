param([ValidatePattern('^(dev|v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))$')][string]$Version = 'dev')
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$web = Join-Path $root "web"
$embedded = Join-Path $root "internal\frontend\dist"
$output = Join-Path $root "bin\zero-devops-shell.exe"
$nodeVersion = "v22.20.0"
$nodeRuntime = Join-Path $root "internal\api\runtime\node-win-x64.zip"
# nodejs.org/dist/v22.20.0/SHASUMS256.txt, node-v22.20.0-win-x64.zip
$nodeHash = "BB819D6EB8F5BFDA294BBC83A7E4EC6539DA67C4233D54B0D655B9248B15E29D"

function Invoke-BuildStep {
    param([string]$Description, [scriptblock]$Command)
    Write-Host "==> $Description"
    & $Command
    if ($LASTEXITCODE -ne 0) {
        throw "$Description failed with exit code $LASTEXITCODE."
    }
}

function Initialize-WindowsCompiler {
    $compilerBin = Join-Path $root "tmp\dev-toolchain\w64devkit\bin"
    if (Test-Path -LiteralPath (Join-Path $compilerBin "gcc.exe")) {
        $env:Path = "$compilerBin;$env:Path"
    }
    foreach ($tool in 'gcc.exe','g++.exe','windres.exe') {
        if (-not (Get-Command $tool -CommandType Application -ErrorAction SilentlyContinue)) {
            throw "Missing $tool. Add x64 MinGW-w64 to PATH or install w64devkit under tmp\dev-toolchain."
        }
    }
    $target = & gcc.exe -dumpmachine
    if ($LASTEXITCODE -ne 0 -or $target -notmatch '^x86_64.*mingw') {
        throw "Expected x64 MinGW-w64, found $target."
    }
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '1'
    $env:CC = 'gcc'
    $env:CXX = 'g++'

    $candidates = @(
        if ($env:GOROOT) { Join-Path $env:GOROOT 'bin\go.exe' }
        if ($env:MISE_INSTALLS_DIR) { Join-Path $env:MISE_INSTALLS_DIR 'go\global\bin\go.exe' }
        (Get-Command go.exe -All -CommandType Application -ErrorAction SilentlyContinue).Source
    )
    foreach ($candidate in $candidates) {
        if (!$candidate -or !(Test-Path -LiteralPath $candidate -PathType Leaf)) { continue }
        try {
            $sdk = & $candidate env GOROOT 2>$null
            if ($LASTEXITCODE -ne 0 -or !$sdk) { continue }
            $goBin = Join-Path $sdk 'bin'
            if (!(Test-Path -LiteralPath (Join-Path $goBin 'go.exe'))) { continue }
            $env:Path = "$goBin;$env:Path"
            & go.exe version
            if ($LASTEXITCODE -eq 0) { return }
        } catch { Write-Verbose $_ }
    }
    throw 'No working Go SDK. Check GOROOT, MISE_INSTALLS_DIR or PATH.'
}

function Initialize-PortableNode {
    if (!(Test-Path -LiteralPath $nodeRuntime -PathType Leaf) -or
        (Get-FileHash -LiteralPath $nodeRuntime -Algorithm SHA256).Hash -ne $nodeHash) {
        $archive = Join-Path $stage 'node.zip'
        Write-Host "Downloading Node.js $nodeVersion (missing or invalid cache)..."
        Invoke-WebRequest -UseBasicParsing -Uri "https://nodejs.org/dist/$nodeVersion/node-$nodeVersion-win-x64.zip" -OutFile $archive
        if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $nodeHash) {
            throw 'Portable Node.js checksum mismatch. Build stopped.'
        }
        Copy-Item -LiteralPath $archive -Destination $nodeRuntime -Force
    }
    # Use the same verified runtime for the build and the packaged app, independent of NVM.
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::ExtractToDirectory($nodeRuntime, $stage)
    $nodeBin = Join-Path $stage "node-$nodeVersion-win-x64"
    $env:Path = "$nodeBin;$env:Path"
    $script:nodeExe = Join-Path $nodeBin 'node.exe'
    $script:npmCli = Join-Path $nodeBin 'node_modules\npm\bin\npm-cli.js'
    Invoke-BuildStep 'Portable Node.js' { & $nodeExe --version }
}

function Build-WebApplication {
    Push-Location -LiteralPath $web
    try {
        & $nodeExe (Join-Path $PSScriptRoot 'check-web-deps.mjs')
        if ($LASTEXITCODE -eq 1) {
            Invoke-BuildStep 'Install locked web dependencies' { & $nodeExe $npmCli ci --include=dev --include=optional --no-audit --no-fund }
        } elseif ($LASTEXITCODE -ne 0) {
            throw 'Could not validate web dependencies.'
        }
        $tests = @(Get-ChildItem -LiteralPath 'tests' -Filter '*.test.mjs' -File | ForEach-Object { $_.FullName })
        Invoke-BuildStep 'Web tests' { & $nodeExe --test @tests }
        Invoke-BuildStep 'Vue production build' { & $nodeExe $npmCli run build }
    } finally { Pop-Location }

    $fresh = Join-Path $stage 'dist'
    Copy-Item -LiteralPath (Join-Path $web 'dist') -Destination $fresh -Recurse
    if (!(Test-Path -LiteralPath (Join-Path $fresh 'index.html') -PathType Leaf)) {
        throw 'Missing web entry point.'
    }
    # Keep the QR notices at their original public URL in the embedded frontend.
    Copy-Item -LiteralPath (Join-Path $root 'docs\QRCODE_UPSTREAM.md') -Destination (Join-Path $fresh 'tools\qrcode\UPSTREAM.md')
    # Swap complete trees so previous Vite chunks cannot be included by go:embed.
    $previous = Join-Path $stage 'previous-dist'
    if (Test-Path -LiteralPath $embedded) {
        $current = Get-Item -LiteralPath $embedded
        if (!$current.PSIsContainer -or ($current.Attributes -band [IO.FileAttributes]::ReparsePoint) -or
            $current.FullName -ne (Join-Path $root 'internal\frontend\dist')) {
            throw "Unexpected embed directory: $embedded"
        }
        [IO.Directory]::Move($current.FullName, $previous)
    }
    try {
        [IO.Directory]::Move($fresh, $embedded)
    } catch {
        if (Test-Path -LiteralPath $previous) { [IO.Directory]::Move($previous, $embedded) }
        throw
    }
}

$before = @{}
foreach ($name in 'Path','CGO_ENABLED','GOOS','GOARCH','CC','CXX') {
    $before[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}
$stage = Join-Path $root ('tmp\package-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $stage -Force | Out-Null
Push-Location -LiteralPath $root
try {
    Initialize-WindowsCompiler
    Initialize-PortableNode
    & (Join-Path $PSScriptRoot 'generate-windows-resources.ps1')
    Invoke-BuildStep 'Source scanner' { & $nodeExe (Join-Path $root 'scanner\build.mjs') }
    Build-WebApplication
    Invoke-BuildStep 'Go tests' { & go.exe test ./... }
    $binary = Join-Path $stage 'zero-devops-shell.exe'
    Invoke-BuildStep 'Windows executable' { & go.exe build -trimpath -ldflags="-s -w -H=windowsgui -X main.version=$Version" -o $binary ./cmd/server }
    $reader = [IO.BinaryReader]::new([IO.File]::OpenRead($binary))
    try {
        $reader.BaseStream.Position = 60
        $offset = $reader.ReadUInt32()
        $reader.BaseStream.Position = $offset
        if ($reader.ReadUInt32() -ne 0x4550 -or $reader.ReadUInt16() -ne 0x8664) { throw 'Invalid x64 executable.' }
        $reader.BaseStream.Position = $offset + 92
        if ($reader.ReadUInt16() -ne 2) { throw 'Expected a Windows GUI executable.' }
    } finally { $reader.Dispose() }
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $output) | Out-Null
    if (Test-Path -LiteralPath $output -PathType Leaf) {
        [IO.File]::Replace($binary, $output, (Join-Path $stage 'previous.exe'))
    } else {
        [IO.File]::Move($binary, $output)
    }
    # Keep the legacy filename for installed clients and existing update URLs.
    $portable = Join-Path $root 'bin\ToolJelly.exe'
    Copy-Item -LiteralPath $output -Destination $portable -Force
    $artifact = Get-Item -LiteralPath $portable
    Write-Host "Built $portable ($([Math]::Round($artifact.Length / 1MB, 2)) MB)"
    Write-Host "SHA256: $((Get-FileHash -LiteralPath $portable -Algorithm SHA256).Hash)"
} finally {
    Pop-Location
    foreach ($name in $before.Keys) { [Environment]::SetEnvironmentVariable($name, $before[$name], 'Process') }
    $scratch = Get-Item -LiteralPath $stage
    if ($scratch.Parent.FullName -eq (Join-Path $root 'tmp') -and $scratch.Name -match '^package-[0-9a-f]{32}$' -and
        !($scratch.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        Remove-Item -LiteralPath $scratch.FullName -Recurse -Force -ErrorAction Continue
    }
}
