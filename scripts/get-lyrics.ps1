param(
    [string]$Id = "",
    [string]$Source = "",
    [int]$Index = 0
)

$ErrorActionPreference = "Stop"

powershell -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot "ensure-service.ps1") | Out-Null

$params = @()
if ($Id -and $Source) {
    $params += "id=$([uri]::EscapeDataString($Id))"
    $params += "source=$([uri]::EscapeDataString($Source))"
}
if ($Index -gt 0) {
    $params += "index=$Index"
}

$url = "http://127.0.0.1:37808/lyrics?" + ($params -join "&")
Invoke-RestMethod $url | ConvertTo-Json -Depth 6
