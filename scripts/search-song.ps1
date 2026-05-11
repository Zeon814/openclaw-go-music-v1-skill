param(
    [Parameter(Mandatory = $true)]
    [string]$Query
)

$ErrorActionPreference = "Stop"
$projectRoot = Split-Path -Parent $PSScriptRoot

powershell -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot "ensure-service.ps1") | Out-Null

$q = [uri]::EscapeDataString($Query)
Invoke-RestMethod "http://127.0.0.1:37808/search?q=$q" | ConvertTo-Json -Depth 6
