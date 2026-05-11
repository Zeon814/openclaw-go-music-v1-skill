param(
    [Parameter(Mandatory = $true)]
    [string]$Id,
    [Parameter(Mandatory = $true)]
    [string]$Source,
    [string]$OutDir = "",
    [string]$Name = "",
    [string]$Artist = ""
)

$ErrorActionPreference = "Stop"

powershell -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot "ensure-service.ps1") | Out-Null

$body = @{
    id = $Id
    source = $Source
    out_dir = $OutDir
    name = $Name
    artist = $Artist
} | ConvertTo-Json

Invoke-RestMethod "http://127.0.0.1:37808/download" -Method Post -Body $body -ContentType "application/json; charset=utf-8" | ConvertTo-Json -Depth 6
