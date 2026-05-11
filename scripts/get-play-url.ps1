param(
    [Parameter(Mandatory = $true)]
    [string]$Id,
    [Parameter(Mandatory = $true)]
    [string]$Source,
    [string]$Name = "",
    [string]$Artist = ""
)

$ErrorActionPreference = "Stop"

powershell -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot "ensure-service.ps1") | Out-Null

$params = @(
    "id=$([uri]::EscapeDataString($Id))",
    "source=$([uri]::EscapeDataString($Source))"
)
if ($Name) { $params += "name=$([uri]::EscapeDataString($Name))" }
if ($Artist) { $params += "artist=$([uri]::EscapeDataString($Artist))" }

$url = "http://127.0.0.1:37808/play?" + ($params -join "&")
Invoke-RestMethod $url | ConvertTo-Json -Depth 6
