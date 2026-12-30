param(
    [string]$ApiUrl = "http://127.0.0.1:2599",
    [string]$Token = $env:TELESRV_ADMIN_API_TOKEN,
    [string]$Dir = "data/official-gifts",
    [switch]$RegularOnly,
    [switch]$CollectibleOnly,
    [switch]$NoCollectibles,
    [switch]$DryRun
)

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    if (-not $Token -and (Test-Path ".env")) {
        $line = Get-Content ".env" | Where-Object { $_ -match '^TELESRV_ADMIN_API_TOKEN=' } | Select-Object -First 1
        if ($line) {
            $Token = ($line -split '=', 2)[1].Trim().Trim('"').Trim("'")
        }
    }
    if (-not $Token) {
        throw "Set -Token or TELESRV_ADMIN_API_TOKEN (or define it in .env)"
    }
    $bin = Join-Path $repoRoot "bin\mtpsrv-giftimport.exe"
    $argsList = @("-api", $ApiUrl, "-token", $Token, "-dir", $Dir)
    if ($RegularOnly)     { $argsList += "-regular-only" }
    if ($CollectibleOnly) { $argsList += "-collectible-only" }
    if ($NoCollectibles)  { $argsList += "-no-collectibles" }
    if ($DryRun)          { $argsList += "-dry-run" }

    if (Test-Path $bin) {
        & $bin @argsList
    } else {
        go run ./cmd/giftimport @argsList
    }
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
} finally {
    Pop-Location
}
