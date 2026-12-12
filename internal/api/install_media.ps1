# Embedded into the Go executable. ZDS_MEDIA_DIR is a new directory created by the host.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
$root = $env:ZDS_MEDIA_DIR
$env:UV_PYTHON_INSTALL_DIR = Join-Path $root 'python'
$env:UV_CACHE_DIR = Join-Path $root 'cache'
$env:UV_NO_PROGRESS = '1'
$env:PYTHONUTF8 = '1'
$env:PYTHONNOUSERSITE = '1'
$venv = Join-Path $root 'venv'
$bin = Join-Path $venv 'Scripts'
$python = Join-Path $bin 'python.exe'

function Invoke-SetupStep {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "安装步骤执行失败，退出码 $LASTEXITCODE" }
}

try {
    Write-Output 'STEP:正在下载并校验安装工具'
    $archive = Join-Path $root 'uv.zip'
    $url = 'https://files.pythonhosted.org/packages/38/82/94f08992eeb193dc3d5baac437d1867cd37f040f34c7b1a4b1bde2bc4b4b/uv-0.8.22-py3-none-win_amd64.whl'
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $archive -TimeoutSec 300
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne 'cda349c9ea53644d8d9ceae30db71616b733eb5330375ab4259765aef494b74e') {
        throw '安装工具校验失败，请检查网络后重试'
    }
    $tools = Join-Path $root 'tools'
    Expand-Archive -LiteralPath $archive -DestinationPath $tools
    $uv = (Get-ChildItem -LiteralPath $tools -Filter uv.exe -File -Recurse | Select-Object -First 1).FullName
    if (!$uv) { throw '安装包中缺少 uv.exe' }
    Write-Output 'STEP:正在准备独立的 Python 3.12 环境'
    Invoke-SetupStep $uv @('--no-config','venv','--managed-python','--python','3.12',$venv)
    Write-Output 'STEP:正在安装 Whisper、音频处理工具和运行依赖'
    Invoke-SetupStep $uv @('--no-config','pip','install','--python',$python,'openai-whisper==20250625','imageio-ffmpeg==0.6.0')
    Write-Output 'STEP:正在配置 FFmpeg'
    $ffmpeg = Get-ChildItem -LiteralPath (Join-Path $venv 'Lib\site-packages\imageio_ffmpeg\binaries') -Filter 'ffmpeg*.exe' -File | Select-Object -First 1
    if (!$ffmpeg) { throw '安装包中缺少 FFmpeg' }
    Copy-Item -LiteralPath $ffmpeg.FullName -Destination (Join-Path $bin 'ffmpeg.exe')
    $env:PATH = $bin + ';' + $env:PATH
    Write-Output 'STEP:正在验证 Whisper 和 FFmpeg'
    Invoke-SetupStep (Join-Path $bin 'ffmpeg.exe') @('-version')
    Invoke-SetupStep (Join-Path $bin 'whisper.exe') @('--help')
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 1
}
