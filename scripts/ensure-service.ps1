$ErrorActionPreference = "Stop"

$projectRoot = Split-Path -Parent $PSScriptRoot
$serviceDir = Join-Path $projectRoot "service"
$cacheDir = Join-Path $serviceDir ".cache"
$goCacheDir = Join-Path $cacheDir "go-build"
$port = "37808"
$healthUrl = "http://127.0.0.1:$port/healthz"
$stdoutLog = Join-Path $serviceDir "service.log"
$stderrLog = Join-Path $serviceDir "service.err.log"
$toolsRoot = Join-Path $HOME ".openclaw\tools"
$backendRepoDir = Join-Path $toolsRoot "go-music-api"
$backendCacheDir = Join-Path $backendRepoDir ".cache\go-build"
$backendLogDir = Join-Path $backendRepoDir "logs"
$backendStdoutLog = Join-Path $backendLogDir "server.log"
$backendStderrLog = Join-Path $backendLogDir "server.err.log"
$backendHealthUrl = "http://127.0.0.1:8080/swagger/index.html"

function Test-ServiceReady {
    try {
        $resp = Invoke-RestMethod $healthUrl -TimeoutSec 3
        return [bool]$resp.ok
    } catch {
        return $false
    }
}

function Test-BackendReady {
    try {
        $resp = Invoke-WebRequest -UseBasicParsing $backendHealthUrl -TimeoutSec 5
        return ($resp.StatusCode -ge 200 -and $resp.StatusCode -lt 400)
    } catch {
        return $false
    }
}

function Start-PowershellScript {
    param(
        [string]$ScriptPath,
        [string]$WorkingDirectory,
        [string]$StdoutLog,
        [string]$StderrLog
    )

    Start-Process -FilePath "powershell.exe" `
        -ArgumentList @("-NoProfile", "-ExecutionPolicy", "Bypass", "-File", $ScriptPath) `
        -WorkingDirectory $WorkingDirectory `
        -RedirectStandardOutput $StdoutLog `
        -RedirectStandardError $StderrLog `
        -WindowStyle Hidden | Out-Null
}

function Ensure-BackendReady {
    if (Test-BackendReady) {
        return
    }

    if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
        throw "git is required but was not found in PATH."
    }

    New-Item -ItemType Directory -Force -Path $toolsRoot | Out-Null

    if (-not (Test-Path $backendRepoDir)) {
        git clone https://github.com/guohuiyuan/go-music-api.git $backendRepoDir
    } else {
        Push-Location $backendRepoDir
        try {
            git pull --ff-only
        } finally {
            Pop-Location
        }
    }

    if (Test-BackendReady) {
        return
    }

    New-Item -ItemType Directory -Force -Path $backendCacheDir | Out-Null
    New-Item -ItemType Directory -Force -Path $backendLogDir | Out-Null

    $backendBootstrapScript = Join-Path $backendRepoDir "run-go-music-api.ps1"
    $backendBootstrapContent = @"
$ErrorActionPreference = 'Stop'
$env:GOCACHE = '$($backendCacheDir -replace "'", "''")'
Set-Location '$($backendRepoDir -replace "'", "''")'
go run main.go
"@
    Set-Content -Path $backendBootstrapScript -Value $backendBootstrapContent -Encoding UTF8

    Start-PowershellScript `
        -ScriptPath $backendBootstrapScript `
        -WorkingDirectory $backendRepoDir `
        -StdoutLog $backendStdoutLog `
        -StderrLog $backendStderrLog

    for ($i = 0; $i -lt 20; $i++) {
        Start-Sleep -Seconds 2
        if (Test-BackendReady) {
            return
        }
    }

    throw "go-music-api did not become ready on 127.0.0.1:8080."
}

if (Test-ServiceReady) {
    Write-Output "SERVICE_READY $healthUrl"
    exit 0
}

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "go is required but was not found in PATH."
}

Ensure-BackendReady

New-Item -ItemType Directory -Force -Path $goCacheDir | Out-Null
$bootstrapScript = Join-Path $serviceDir "run-service.ps1"
$bootstrapContent = @"
$ErrorActionPreference = 'Stop'
$env:GOCACHE = '$($goCacheDir -replace "'", "''")'
Set-Location '$($serviceDir -replace "'", "''")'
go run .
"@
Set-Content -Path $bootstrapScript -Value $bootstrapContent -Encoding UTF8

Start-PowershellScript `
    -ScriptPath $bootstrapScript `
    -WorkingDirectory $serviceDir `
    -StdoutLog $stdoutLog `
    -StderrLog $stderrLog

for ($i = 0; $i -lt 20; $i++) {
    Start-Sleep -Seconds 2
    if (Test-ServiceReady) {
        Write-Output "SERVICE_READY $healthUrl"
        exit 0
    }
}

throw "openclaw-go-music-v1 service did not become ready."
